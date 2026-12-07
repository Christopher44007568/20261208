# 本地术语别名冲突器（termalias）

检测同一概念在不同模块中使用的缩写、大小写与翻译变体，支持合并别名、查看受影响文本、
撤销合并、模拟接口同步，以及带前置条件检查的检查点回退。纯 Go 实现，可离线运行。

## 领域模型与分组

- `term.Alias`：一条别名观测，含概念 ID、模块、语言、表面形式、变体类型与受影响文本引用。
- 冲突按 **概念 + 模块 + 语言** 分组（`term.GroupKey`），组内含两个及以上不同表面形式即构成冲突。
- 同形异义（同一语言/模块下同一表面形式绑定到不同概念）记录为 `term.Homonym`，**禁止合并**。
- 每条原始别名映射与受影响文本在合并、撤销、回退后始终保留。

## 关键不变量

- 合并只改状态与规范名，不删除任何原始 `Alias` 或 `TextRef`。
- 撤销把组恢复为 `pending`，别名来源（provenance）与文本引用不丢失，并写入审计事件。
- 同形异义由 `merge.Service.guard` 拦截，跨概念合并返回 `HomonymError`。
- 新摄入的别名若带来新的表面形式，已合并组自动回到 `pending`（`term.Ingest`）。
- 模拟器响应带 `Placeholder` 标记；`RequireAuthoritative` 拒绝把占位数据当作最终答案。
- 回退先比对检查点之后的所有提交；前置条件不足或存在两处同时改动时**暂停并给出原因**，不静默覆盖。

## 目录结构

| 包 | 职责 |
| --- | --- |
| `term` | 模型、冲突检测、同形异义发现、新增别名摄入 |
| `merge` | 合并/撤销、同形异义防护、审计事件 |
| `simulator` | Go 接口模拟器、空结果样例、本地重试、占位防护 |
| `store` | JSON 状态持久化、版本号（提交序列）、不可变检查点 |
| `checkpoint` | 后续提交比对、前置条件校验、受保护回退 |
| `cmd/termalias` | CLI 与端到端 `demo` |

## 快速开始

```bash
cd termalias
go test ./...

# 端到端演示（检测→同形异义拦截→合并→撤销→新增冲突→模拟同步→检查点回退）
go run ./cmd/termalias demo

# 数据目录默认 ./.termalias-data，可用环境变量隔离
TERMALIAS_DATA_DIR=/tmp/ta-data go run ./cmd/termalias detect
TERMALIAS_DATA_DIR=/tmp/ta-data go run ./cmd/termalias groups
```

## CLI 命令

```bash
termalias detect                                    # 检测并持久化冲突
termalias groups                                    # 查看分组与受影响文本
termalias merge -group G -canonical Account \
    -surfaces "Account,acct,ACCT"                   # 合并（保留全部原映射）
termalias undo -group G                             # 撤销合并，不丢失别名来源
termalias sync -mode empty|transient|sample         # 接口模拟器
termalias sync -mode transient -failures 2 -attempts 4
termalias sync -require-authoritative               # 占位数据会被拒绝
termalias checkpoint -label baseline                # 创建检查点
termalias checkpoint                                # 列出检查点
termalias rollback -to baseline                     # 比对后续提交，条件不足则暂停
termalias rollback -to baseline -force              # 审阅差异后强制回退
termalias rollback -to baseline -concurrent-group G # 模拟两处同时改动，回退暂停
```

## 回退前置条件（暂停原因码）

- `checkpoint_missing`：目标检查点不存在。
- `no_subsequent_commit`：当前状态已等于目标检查点，无后续提交可回退。
- `divergent_subsequent_commit`：后续提交改动了冲突组，需先审阅 `Report` 再显式 `force`。
- `concurrent_change`：另一处（如 worker-2）正在改动同一冲突组，先解决并发再回退。

## 示例数据

`cmd/termalias/sampledata.go` 内置跨模块、跨语言的缩写（`acct`/`svc`）、大小写（`ACCT`/`SVC`）、
翻译变体（`账户`/`账号`），以及 `c_account` 与 `c_ledger` 共享表面形式 `账号` 的同形异义场景。
