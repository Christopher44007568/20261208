# 20261208

Repository initialized for 20261208.

## 翻译资源键批量重命名工作台

批量重命名翻译资源键，同步更新多个语言文件（`data/locales/*.json`）与本地模板引用（`data/templates/*.html` 中的 `t('key')`）。

### 运行

```bash
go run ./server          # 默认 :8090，可用 PORT 环境变量覆盖
# 打开 http://localhost:8090
```

### 测试

```bash
go test ./...
```

### 功能

- 重命名前预览：逐项展示每个键在所有语言文件中的值与全部模板引用（文件、行号、片段）。
- 冲突键 / 重复键 / 遗漏引用逐项列出；冲突键必须逐项勾选确认后才能执行。
- 事务式应用：任一文件写入失败即整体回滚，不会留下新旧键混用；撤销可恢复原始键名与引用。
- 新增同义键（旧键不存在、新键已存在）不会被自动当作重命名。
- 本地联调由 Go 请求处理器承担：模拟模式对重命名请求重复返回同一测试响应，可切换场景（全部成功 / 冲突键 / 重复目标键 / 遗漏引用 / 部分失败回滚）。
- 应用与撤销结果按「对象 + 筛选」持久化到 `data/results.json`，切换对象或筛选条件后自动展示对应已保存结果。

### API

- `GET /api/scenarios` / `POST /api/scenario` — 查看 / 切换联调场景
- `POST /api/rename/preview` — 预览（`?mock=1` 使用场景模拟数据）
- `POST /api/rename/apply` — 执行（携带 `confirmed` 逐项确认的冲突键）
- `POST /api/rename/undo` — 撤销（携带 `undoToken`）
- `GET /api/results?object=&filter=` — 查询已保存结果
- `POST /api/fixtures/reset` — 重置演示数据
