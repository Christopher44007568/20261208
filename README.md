# 20261208

Repository initialized for 20261208.

## 语言切换动画协调器（langswitch）

运行时语言切换的过渡协调器，保证标题、表单标签与动态提示不混语言：

- `coordinator.go` — 协调器：连续切换只提交最后一次语言并取消未完成请求；
  旧 epoch 的迟到结果丢弃；失败保留上一份完整语言；标题/标签/提示随
  Bundle 在同一事务中整体提交；源对象删除后展示、保存与执行记录保持一致。
- `simulator.go` — 语言资源接口模拟器，可注入延迟、失败、残缺资源与
  不响应取消的"旧模块"行为。
- `scenarios.go` — 边界场景生成器，输出展示/保存/执行三方核对数据。
- `cmd/langsim` — 运行全部边界场景并写出 `artifacts/boundary-data.json`。

```sh
go test -race .        # 运行不变量测试
go run ./cmd/langsim   # 生成可核对的边界数据
```
