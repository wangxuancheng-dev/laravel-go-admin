# 时间与时区

控制台里的瞬间时间跟登录用户的时区走。固定墙上时间不跟：日期或日期时间按写入时的原文保存、原文显示。区分这两种值看存储方式，不看字段名是否以 `_at` 结尾，也不看字符串里有没有时分秒。

可选的显示与筛选时区是 `UTC` 和 `Asia/Shanghai`。前端目录 `resources/js/lib/timezone.ts` 必须与 `clocktz.Supported` 一致，由 `go test ./tests/lint` 检查。用户偏好优先；没有偏好时用设置里的工作区 `default_timezone`。

## 瞬间与固定墙上时间

| 种类 | 常见存储 | 库里存什么 | 怎么显示 | 范围筛选 |
|------|----------|------------|----------|----------|
| 瞬间 | `timestamp` 列、`time.Time` | UTC 时刻，JSON 如 `2026-12-19T02:00:00Z` | 用 `formatDateTime` / `useFormatDateTime` 按用户时区格式化 | 墙上时间加 `tz`；服务端用 `clocktz.WhereRange` |
| 固定墙上时间 | `string`，值为 `YYYY-MM-DD` 或 `YYYY-MM-DD HH:mm:ss`（也可到分钟） | 本身是什么时间就存什么时间，不做 UTC 换算 | 原样显示这段文本 | 按原文比较；不要走 `WhereRange`，也不用用户的 `tz` |

瞬间的例子：`created_at`、`paid_at`、`published_at`、`expires_at`。

固定墙上时间的例子：

- 只有日期：仪表盘与 API 用量的 `day`（UTC 日历日）、支付对账单的 `day`（北京时间账单日）
- 带时间：渠道对账单上的成交、完成时间等，按对方账单给出的 `YYYY-MM-DD HH:mm:ss` 原文保留

有时分秒不等于要换用户时区。只要库里是不带偏移的日期时间字符串，切换用户时区后显示保持不变。

任务的 `due_at` 名字像瞬间，列也是 `timestamp`。表单仍只选 `YYYY-MM-DD`；服务端把这一天写成 UTC 的 `00:00:00`。以列类型为准。

套餐截止（`trial_ends_at`、`plan_expires_at`）是瞬间。表单提交日历日和 `tz`；服务端存该本地日结束时的 UTC 时刻。

## 显示

显示瞬间的页面调用 `useFormatDateTime()`。切换时区后，这些值会重新格式化。

显示固定墙上时间的页面直接输出库里的字符串。不要把 `YYYY-MM-DD` 或 `YYYY-MM-DD HH:mm:ss` 交给 `formatDateTime`：后者会把这段无偏移文本当成瞬间来解析。

操作日志和安全日志的 CSV 把瞬间写成 UTC 的 RFC 3339。API JSON 使用模型已经返回的 UTC 时间戳。

## 列表范围筛选

`DateRangePicker` 写出 `YYYY-MM-DD`。`DateTimeRangePicker` 写出 `YYYY-MM-DDTHH:mm`。两个控件都不带时区，值只是墙上时间文本。

筛瞬间列时，列表请求还会把当前时区作为固定查询参数 `tz` 带上：

```ts
useListQuery(path, { from, to, … }, { fixed: { tz: timezone } });
```

服务端用 `clocktz.DateRange` 按该时区读取 `from` / `to`，再用 `clocktz.WhereRange` 收窄时间戳列。只写日期的边界包含整个本地日；写到分钟的边界包含该分钟。无法识别的 `tz` 按 UTC 处理。`DateRange` 也能读 `YYYY-MM-DD HH:mm:ss`，那是给瞬间列的筛选边界用的，不是把固定墙上时间列改成跟用户时区走。

同一列表可以筛多个瞬间列。每一段范围用自己的查询参数（`from`/`to`、`paid_from`/`paid_to` 等），各绑一个选择器，并对每一列用同一个 `tz` 调用一次 `WhereRange`。多段范围是 AND 关系。

固定墙上时间列按库里的原文比较。筛选值用同一格式，例如日期对日期、`YYYY-MM-DD HH:mm:ss` 对同样格式的字符串。

## 新增字段

1. 先判断这个值是某一刻，还是一段固定墙上时间。
2. 瞬间存 UTC 的 `timestamp` / `time.Time`。固定墙上时间存 `YYYY-MM-DD` 或 `YYYY-MM-DD HH:mm:ss` 文本，写入什么就存什么。
3. 瞬间用 `formatDateTime` 显示。固定墙上时间显示库里的字符串。
4. 列表上筛瞬间范围时，复用 `DateTimeRangePicker`（或 `DateRangePicker`），带上 `tz`，用 `WhereRange` 过滤。
5. 固定墙上时间，以及外部账单日、银行日、账单上的原文时间，保持它们自己的日历和时钟。
