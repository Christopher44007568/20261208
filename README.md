# 交互式路线约束器

带方向、时段、容量、访问四类约束的交互式路线规划工具。Go 本地服务提供
约束求解与失败分支诊断，原生 SVG 单页前端提供节点关闭/折叠、多候选路线
对比与按对象隔离的草稿恢复。仅依赖 Go 标准库，无外部服务依赖。

## 运行

```bash
go run ./cmd/server -addr 127.0.0.1:8080 -static web
# 浏览器打开 http://127.0.0.1:8080/
```

验证：

```bash
go test ./...          # 单元 + HTTP 端到端测试
bash scripts/smoke.sh  # 需先启动服务，可用 BASE 覆盖地址
```

## 约束模型

每条边按固定五个阶段依次过滤，任一阶段失败即产生独立的拒绝原因：

1. `direction` — 单向边禁止反向通行，双向边两个方向均可
2. `closed` — 出发或目标路线点已关闭
3. `capacity` — 剩余容量为 0（与时段过滤相互独立）
4. `window` — 出发时刻不在开放时段（支持跨午夜时段）
5. `access` — 角色不在边或目标节点的允许名单内（`vip` 继承普通通行权）

候选路线由 Yen K 最短无环路径算法生成，所有候选共享同一对起终点，
按路径权重升序返回，供前端并排比较。

## 需求到实现的对应关系

- 方向、时段、容量、访问限制：`internal/graph/filter.go` 五阶段过滤
- 多候选路线比较、共同起终点：`internal/graph/yen.go` + `web/app.js` 对比卡片
- 关闭路线点立即重算受影响路线：`internal/store/state.go` 关闭后版本号递增、
  整批搜索缓存清空，前端关闭回调后自动重新搜索
- 容量与访问时段分别过滤：两者是独立阶段，诊断分别输出 `capacity`/`window`
- 折叠不改变图语义：折叠仅为视图标记，不递增版本、不清缓存，且被刻意
  排除在语义哈希之外（`internal/store/hash.go`），测试断言折叠前后路径一致
- 恢复点后旧缓存失效：恢复与关闭走同一版本递增路径
- 并发修改下只恢复对应对象草稿：草稿以对象 ID 为键隔离
  （`internal/store/draft.go`），重入仅按当前对象 ID 读取
- Go 本地服务输出失败分支候选、可重复验证：
  `POST /api/failures/diagnose` 产出候选与图哈希，
  `GET /api/failures/{id}/verify` 无副作用重算，可反复调用

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/graph` | 图快照、版本号、语义哈希、关闭点列表 |
| POST | `/api/search` | 约束搜索，返回候选路线、过滤诊断与缓存命中标记 |
| POST | `/api/waypoints/{id}/close` | 关闭路线点（缓存失效） |
| POST | `/api/waypoints/{id}/restore` | 恢复路线点（缓存失效） |
| POST | `/api/waypoints/{id}/fold` | 折叠/展开（仅视图，语义不变） |
| POST | `/api/failures/diagnose` | 输出失败分支候选 |
| GET | `/api/failures/{id}/verify` | 重复验证失败分支 |
| PUT | `/api/drafts/{objectId}` | 保存对象草稿 |
| GET | `/api/drafts/{objectId}` | 恢复指定对象草稿 |
| GET | `/api/drafts` | 列出全部草稿（验证隔离性） |

## 目录结构

```
cmd/server/      服务入口
internal/graph/  图模型、五阶段过滤、Dijkstra、Yen K 最短路径
internal/store/  版本化缓存、关闭/折叠状态、失败候选、草稿隔离
internal/api/    HTTP 路由与 JSON 接口
web/             原生 SVG/JS 单页前端
scripts/         冒烟脚本
```
