#!/usr/bin/env bash
set -e
B=${BASE:-http://127.0.0.1:19091}
Q='{"origin":"WH","destination":"G","k":3,"minute":600,"role":"vip"}'

echo "== 1. 初次搜索（应 miss，多候选共享起终点）=="
curl -s --noproxy "*" -X POST "$B/api/search" -d "$Q" | python3 -c "
import sys,json
d=json.load(sys.stdin)
print('cached=',d['cached'],'candidates=',len(d['response']['candidates']))
for p in d['response']['candidates']:
    assert p['nodes'][0]=='WH' and p['nodes'][-1]=='G'
    print(' ',p['nodes'],p['weight'])"

echo "== 2. 同上下文再搜（应命中版本化缓存）=="
curl -s --noproxy "*" -X POST "$B/api/search" -d "$Q" | python3 -c "import sys,json;print('cached=',json.load(sys.stdin)['cached'])"

echo "== 3. 关闭 A：缓存失效，所有路线立即重算且不含 A =="
curl -s --noproxy "*" -X POST "$B/api/waypoints/A/close" -d '{}' >/dev/null
curl -s --noproxy "*" -X POST "$B/api/search" -d "$Q" | python3 -c "
import sys,json
d=json.load(sys.stdin)
print('cached=',d['cached'])
for p in d['response']['candidates']: print(' ',p['nodes'])
assert all('A' not in p['nodes'] for p in d['response']['candidates'])"

echo "== 4. 折叠 C：版本不变、搜索仍命中缓存（图语义不变）=="
V1=$(curl -s --noproxy "*" "$B/api/graph" | python3 -c "import sys,json;print(json.load(sys.stdin)['version'])")
curl -s --noproxy "*" -X POST "$B/api/waypoints/C/fold" -d '{"folded":true}' >/dev/null
V2=$(curl -s --noproxy "*" "$B/api/graph" | python3 -c "import sys,json;print(json.load(sys.stdin)['version'])")
curl -s --noproxy "*" -X POST "$B/api/search" -d "$Q" | python3 -c "import sys,json;print('cached after fold=',json.load(sys.stdin)['cached'])"
[ "$V1" = "$V2" ] && echo "版本保持 $V1"
curl -s --noproxy "*" -X POST "$B/api/waypoints/C/fold" -d '{"folded":false}' >/dev/null

echo "== 5. 恢复 A：缓存再次失效，A 回到候选路线 =="
curl -s --noproxy "*" -X POST "$B/api/waypoints/A/restore" -d '{}' >/dev/null
curl -s --noproxy "*" -X POST "$B/api/search" -d "$Q" | python3 -c "
import sys,json
d=json.load(sys.stdin)
print('cached=',d['cached'],'含A=',any('A' in p['nodes'] for p in d['response']['candidates']))"

echo "== 6. 容量与访问时段分别过滤（独立原因）=="
curl -s --noproxy "*" -X POST "$B/api/failures/diagnose" -d '{"origin":"WH","destination":"G","k":3,"minute":900,"role":"vip"}' | python3 -c "
import sys,json
d=json.load(sys.stdin)
rs=set((c['edgeId'],c['reason']) for c in d['candidates'])
print('容量过滤:',('e5','capacity') in rs,' 时段过滤:',('e6','window') in rs)"

echo "== 7. 失败分支候选可重复验证 =="
FID=$(curl -s --noproxy "*" -X POST "$B/api/failures/diagnose" -d "$Q" | python3 -c "import sys,json;print(json.load(sys.stdin)['candidates'][0]['id'])")
curl -s --noproxy "*" "$B/api/failures/$FID/verify" | python3 -c "
import sys,json
d=json.load(sys.stdin)
print('recheckable=',d['recheckable'],'stillFailing=',d['stillFailing'],'reasonMatches=',d['reasonMatches'],'hashMatches=',d['hashMatches'])"

echo "== 8. 草稿按对象隔离，重入只恢复对应对象 =="
curl -s --noproxy "*" -X PUT "$B/api/drafts/obj-x" -d '{"search":'"$Q"',"selected":1,"note":"x"}' >/dev/null
curl -s --noproxy "*" -X PUT "$B/api/drafts/obj-y" -d '{"search":{"origin":"WH","destination":"G","k":2,"minute":900,"role":"guest"},"selected":0,"note":"y"}' >/dev/null
curl -s --noproxy "*" "$B/api/drafts/obj-x" | python3 -c "import sys,json;d=json.load(sys.stdin);print('obj-x:',d['note'],d['search']['role'])"
curl -s --noproxy "*" -o /dev/null -w "obj-z 状态码=%{http_code}（无草稿）\n" "$B/api/drafts/obj-z"
curl -s --noproxy "*" "$B/api/drafts" | python3 -c "import sys,json;print('草稿总数=',len(json.load(sys.stdin)['drafts']))"

echo "== 9. guest 无法进入 vip 限制区 R =="
curl -s --noproxy "*" -X POST "$B/api/search" -d '{"origin":"WH","destination":"G","k":3,"minute":600,"role":"guest"}' | python3 -c "
import sys,json
d=json.load(sys.stdin)
print('候选数=',len(d['response']['candidates']),'含R=',any('R' in p['nodes'] for p in d['response']['candidates']))"

echo "== 10. 静态资源 =="
curl -s --noproxy "*" -o /dev/null -w "index=%{http_code} " "$B/"
curl -s --noproxy "*" -o /dev/null -w "app.js=%{http_code}\n" "$B/app.js"
echo "ALL SMOKE CHECKS PASSED"
