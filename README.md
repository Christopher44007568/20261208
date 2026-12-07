# 20261208

Repository initialized for 20261208.

## Data URI 策略检查器

本地 HTTP 服务，解析图片 / 字体 / 文档的 data URI 引用，校验 MIME、大小与编码方式。

```sh
go build -o datachecker . && ./datachecker
# 打开 http://127.0.0.1:18080
```

- `POST /api/check`：批量校验，带 300–800ms 模拟延迟，返回 requestId / policyVersion / 时间戳等元数据
- `POST /api/recheck`：改写后仅重验单个资源
- 预览在 `sandbox=""` iframe 中渲染，不可信内容不进入主页面
- 前端以 epoch + 条目版本号防止旧请求的迟到响应覆盖已确认结果；筛选切换时旧结果归档
