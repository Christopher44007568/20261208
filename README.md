# 20261208

Repository initialized for 20261208.

## 大型复选列表无障碍摘要器（a11ysummary）

Go 模块 `a11ysummary` 为大型复选列表提供无障碍摘要：

- `simulator.go` — 数据模拟器，按请求版本（`v1`/`v2`/`v3`/`live`）返回结构化载荷
  （`a11y-summary/v1`）；每个请求携带独立 context，可独立取消，互不影响；
  `live` 版本支持删除 / 补齐分组档案等控制动作并通知等待方。
- `summary.go` — 合并当前分组、有效已选（排除优先）、排除项与跨筛选分组的完整
  集合，生成播报文本与稳定签名；摘要基于完整选择 / 排除集合，与可视渲染无关。
- `announce.go` — 虚拟滚动播报器：已回收节点绝不重复播报；批量变更只播报最终
  结果；快速滚动只播报最终分组与数量；清除选择后保留焦点记录。
- `resolve.go` — 依赖等待流程：删除原始对象后依赖记录缺失，摘要进入
  `waiting-dependencies`，只引用稳定 id、不伪造默认值，收到补齐通知后重新请求
  并输出完整摘要。

### 使用

```sh
go test ./...                 # 运行全部不变量与播报行为测试
go run ./cmd/a11ysummary      # 打印边界场景 JSON 报告
go run ./cmd/a11ysummary -o artifacts/report.json
```
