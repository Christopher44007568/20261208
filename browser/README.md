# 事件监听归属审计器（浏览器侧）

跟踪 `window`、`document`、元素与 `Worker` 上监听器的注册位置、归属任务、
卸载阶段与清理状态，定位未清理监听器并支持反复重跑卸载场景。

## 核心能力

- **注册位置归属**：插桩自动捕获调用栈，按任务、卸载阶段、目标、事件、
  注册位置生成 `attributionKey`，重复挂载/重跑只 upsert 同一诊断。
- **引用计数清理**：同一物理监听器被多个实例持有时保留，最后一个实例
  卸载才标记 `cleaned`；仍被其他实例使用时标记 `retained`，不报泄漏。
- **Worker 代际隔离**：每个 Worker 分配单调 `epoch`，销毁后旧代际事件
  拒绝进入当前记录并归入 stale。
- **可恢复导入**：旧数据依赖不满足时进入 recoverable 队列，依赖到达后
  `drainRecoverable()` 重试；缺字段判 invalid，绝不伪造成功值。

## 快速使用

```js
import {
  ListenerAuditor,
  AuditDataImporter,
  findUncleaned,
  servicePayload,
} from './src/index.js';
import { wrapTarget, instrumentWorkers } from './src/instrument.js';

const auditor = new ListenerAuditor();
auditor.registerTask('checkout', { unloadPhase: 'unmount' });
const epoch = auditor.registerWorker('worker-sync');

wrapTarget(window, auditor, {
  taskId: 'checkout',
  instanceId: 'mount-1',
  targetId: 'window',
});
const restoreWorkers = instrumentWorkers(auditor);

// 重跑卸载场景：清空该任务的持有关系，诊断键保留、计数归零，不产生重复。
auditor.rerunTask('checkout');

// 清理后复测：返回仍泄漏的 attributionKey 列表。
const result = auditor.verifyTask('checkout');

// 导入旧数据
const importer = new AuditDataImporter(auditor);
importer.importEnvelope({ tasks: [], records: oldRecords });
importer.drainRecoverable();

// 推送到 Go 本地服务
await fetch('http://127.0.0.1:8787/ingest', {
  method: 'POST',
  headers: { 'content-type': 'application/json' },
  body: JSON.stringify(servicePayload(auditor)),
});
```

## 测试

```bash
node --test
```

24 个用例覆盖去重、重跑、共享监听保留、Worker stale 隔离、
可恢复/无效队列与运行时插桩。端到端演示：`node e2e-demo.js`
（需先启动 `../service`）。
