# 自定义元素降级加载器（含 Go 数据模拟器）

本项目实现一个自定义元素（Custom Elements）的降级加载器，并配套一个用 Go 构建的业务数据模拟器。
元素在未升级、模块加载失败、重复注册等场景下保留静态降级内容；用户可以重试，过期请求只能留档，不能替换已确认结果。

## 目录结构

- `simulator/`：Go HTTP 数据模拟器，按业务键返回模拟记录，支持故障注入
  - `records.go`：种子业务记录与按键查询
  - `main.go`：HTTP 服务、故障规则、静态资源托管
  - `main_test.go`：`httptest` 单元测试
- `web/`：前端降级加载器与演示页面
  - `degradation-loader.js`：与平台 API 解耦的加载器核心（状态机、代次控制、诊断、快照）
  - `browser-adapter.js`：浏览器环境适配器（`customElements`、`fetch`、可见性事件）
  - `modules/`：演示用元素模块，含一个求值即失败的 `broken-card.js`
  - `index.html` / `app.js` / `styles.css`：演示页面与控制面板
- `tests/`：Node 内置测试运行器的假 DOM 测试套件

## 运行

```bash
# 启动模拟器并托管前端（默认 :8080，端口被占用时用 -addr 调整）
cd simulator
go run . -addr :8080 -web ../web

# 或在仓库根目录
npm run serve
```

打开 `http://127.0.0.1:8080/`，页面会注册四个自定义元素，其中 `broken-card` 的模块必然失败并保持静态内容。

## 测试

```bash
# Go 模拟器测试
cd simulator && go test ./...

# 前端加载器测试（Node >= 20，无需第三方依赖）
npm test
```

## 模拟器接口

- `GET /api/records?bizKey=<业务键>`：按业务键返回模拟记录，未知键返回 404
- `GET /api/health`：健康检查
- `POST /api/faults`：注入故障，体为 `{"bizKey":"cust-1001","status":503,"delayMs":200}`；`bizKey:"*"` 表示通配
- `DELETE /api/faults?bizKey=<键>`：清除故障；不带参数清除全部

## 需求与实现映射

- 未升级保留静态内容：加载器只负责定义与升级，不重写宿主 DOM；静态 HTML 始终可读
- 模块失败静态降级：管道任意阶段抛错进入 `degraded`，静态内容保留，错误写入诊断日志
- 重复注册进入诊断：平台同名定义冲突与加载器内部重复注册都只记录诊断，不覆盖既有定义
- 用户可重试且页面状态不重建：`retry()` 复用同一 DOM 节点与条目，仅发起新一轮加载
- 失败后清理未完成定义：`#cleanupReservation` 只移除加载器自己注册的类（测试环境可 `undefine`，浏览器记录诊断）
- 已挂载实例不被强制替换：通过 `customElements.define` 让平台就地升级，加载器不替换节点
- 成功升级保留焦点和输入：加载前捕获 `activeElement`、值与选区，升级后恢复
- 页面恢复可见后过期结果仅留档：`handleVisible()` 盘点在途请求，所有迟到结果按代次进入 `archive`
- 确认结果不被旧请求替换：每轮尝试分配单调递增代次，`#isCurrent` 校验失败即归档
- 导入/重放旧数据留下说明：取消对象与跳过对象建立带 `note` 的条目，归档项带来源标记

## 加载器状态

`idle` → `loading` → `upgraded` / `degraded` / `duplicate` / `canceled` / `skipped`。
其中 `upgraded`、`degraded`、`duplicate` 都是“已确认结果”，旧请求不能覆盖；除 `upgraded` 外都允许用户显式重试。
