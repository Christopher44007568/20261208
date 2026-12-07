#!/usr/bin/env python3
"""End-to-end smoke test for the hierarchical table editor API."""
import json
import sys
import urllib.error
import urllib.request

BASE = sys.argv[1] if len(sys.argv) > 1 else "http://localhost:19091"


def call(method, path, body=None):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(
        BASE + path, data=data, method=method,
        headers={"Content-Type": "application/json"},
    )
    try:
        with urllib.request.urlopen(req) as resp:
            return resp.status, json.loads(resp.read() or b"null")
    except urllib.error.HTTPError as exc:
        return exc.code, json.loads(exc.read() or b"null")


def table(sid):
    _, data = call("GET", f"/api/sessions/{sid}/table")
    return data


def total(t, rid, key="amount"):
    return next(
        a["total"] for a in t["aggregates"]
        if a["recordId"] == rid and a["key"] == key
    )


def main():
    print("== 空结果样例 ==")
    status, empty = call("GET", "/api/empty")
    assert status == 200 and empty["records"] == [] and empty["aggregates"] == []
    print("   records=[], aggregates=[], columns=%d" % len(empty["columns"]))

    _, created = call("POST", "/api/sessions")
    sid = created["sessionId"]
    print(f"== 会话: {sid} ==")

    assert total(table(sid), "r1") == 240
    print("== 初始 r1 子树合计 240 OK ==")

    call("POST", f"/api/sessions/{sid}/selection",
         {"ids": ["r1-1-1", "r1-1-2"], "selected": True})

    status, moved = call("POST", f"/api/sessions/{sid}/move",
                         {"recordId": "r1-2", "newParentId": "r2"})
    assert status == 200
    print("== 跨层移动:", moved["oldPath"], "->", moved["newPath"],
          "受影响节点:", moved["affected"], "==")

    t = table(sid)
    assert total(t, "r1") == 200 and total(t, "r2") == 380
    assert t["paths"]["r1-2"] == "r2/r1-2"
    selected = sorted(r["id"] for r in t["records"] if r["selected"])
    assert selected == ["r1-1-1", "r1-1-2"], selected
    print("== 局部聚合重算正确；折叠/移动后选择仍保留:", selected, "==")

    status, err = call("POST", f"/api/sessions/{sid}/move",
                       {"recordId": "r2", "newParentId": "r2-2"})
    assert status == 422 and "cycle" in err["error"]
    t = table(sid)
    assert next(r for r in t["records"] if r["id"] == "r2")["parentId"] == ""
    print("== 环移动 422 拒绝，无半移动结构 ==")

    status, res = call("POST", f"/api/sessions/{sid}/batch", [
        {"recordId": "r1-1-1", "values": {"amount": 25}},
        {"recordId": "r1-1-2", "refs": ["ghost"]},
    ])
    assert status == 207 and len(res["failed"]) == 1
    t = table(sid)
    selected = sorted(r["id"] for r in t["records"] if r["selected"])
    assert selected == ["r1-1-2"], selected
    unchanged = next(r for r in t["records"] if r["id"] == "r1-1-1")
    assert unchanged["values"]["amount"] == 20
    print("== 批量部分失败 207：仅失败项保留选中，成功项未应用 ==")

    status, _ = call("POST", f"/api/sessions/{sid}/skip",
                     {"recordId": "r1-1-2", "reason": ""})
    assert status == 400
    call("POST", f"/api/sessions/{sid}/skip",
         {"recordId": "r1-1-2", "reason": "缺少财务凭证"})
    t = table(sid)
    skipped = next(r for r in t["records"] if r["id"] == "r1-1-2")
    assert skipped["skipReason"] == "缺少财务凭证" and not skipped["selected"]
    print("== 跳过原因必填且已记录 ==")

    call("POST", f"/api/sessions/{sid}/cancel")
    status, err = call("POST", f"/api/sessions/{sid}/move",
                       {"recordId": "r1-1", "newParentId": "r2"})
    assert status == 409 and "cancelled" in err["error"]
    print("== 取消流程后变更被 409 拒绝 ==")

    call("POST", f"/api/sessions/{sid}/resume")
    for _ in range(5):
        status, _ = call("POST", f"/api/sessions/{sid}/undo")
        if status != 200:
            break
    t = table(sid)
    restored = next(r for r in t["records"] if r["id"] == "r1-2")
    assert restored["parentId"] == "r1"
    assert t["paths"]["r1-2"] == "r1/r1-2"
    print("== 撤销恢复原层级:", t["paths"]["r1-2"], "==")

    _, other = call("POST", "/api/sessions")
    other_t = table(other["sessionId"])
    assert total(other_t, "r1") == 240
    print("== 会话间并发隔离 OK ==")

    print("SMOKE OK")


if __name__ == "__main__":
    main()
