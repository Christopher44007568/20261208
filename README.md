# 20261208

Repository initialized for 20261208.

## 多层文档大纲重排器

Go 测试端点 + 单页前端，支持跨章节移动、层级升降与引用修复。

```sh
go run .          # 监听 :18080
go test ./...     # 引擎测试
```

- `GET /api/state` — 版本化大纲快照
- `POST /api/preview` — 重排前计算受影响内部链接（折叠章节目标参与计算）
- `POST /api/apply` — 原子提交，失败回滚不留半移动结构；只重算相关引用
- `POST /api/undo` — 恢复层级、顺序与原链接
- `GET /api/changes?since=N` — 版本变更日志，用于后台返回时的冲突双方证据
