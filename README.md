# 20261208

观察器兼容包装层：为 `ResizeObserver` / `IntersectionObserver` 提供统一封装，
浏览器缺失原生实现时自动回退到等价轮询。

## 结构

- `src/observer-wrapper.js` — 兼容包装层
  - `CompatResizeObserver` / `CompatIntersectionObserver`：自动选择原生或轮询实现
  - `setImplementation('native' | 'polling' | 'auto')`：切换实现时先取消旧订阅再挂新订阅，不重复回调
  - 页面隐藏（`visibilitychange`）时暂停轮询，恢复可见时立即重新测量
  - `ObserverPool`：按 key 管理组件订阅，组件重建时替换旧订阅，杜绝重复回调
  - `destroy()`：断开全部订阅、停止所有计时器、摘除可见性监听
- `src/pipeline.js` — 多入口并行处理管线
  - `processEntries(entries, stages, { concurrency })`：并行处理不同入口的条目
  - 观察器环节失败时抛出 `ObserverStageError`，始终携带输入来源 `source` 与 `version`
- `go/sampleserver/` — Go 样例接口
  - `GET /observer/next`：按请求到达顺序依次下发固定数据集，便于重复测试
  - `POST /reset`：重置序号，测试可确定性地重复

## 测试

```sh
npm test                 # Node 内置 test runner
cd go && go test ./...   # Go 样例接口
```
