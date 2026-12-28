# 安全默认值

本文说明管理端开箱即用的安全配置，不是渗透测试报告。

## Web 控制台

| 控制项 | 默认 |
|---------|---------|
| 会话认证 | Cookie 会话（`SESSION_DRIVER`，通常为 `database`） |
| CSRF | 变更类表单路由上的框架会话 CSRF |
| RBAC | `authz.Permission` 中间件；菜单在服务端过滤 |
| 跨租户会话 | 会话绑定控制台/租户；Cookie 不跨主机 |
| 已登录浏览器 | 每次登录在 `user_sessions` 留一行（IP、浏览器、最后活动），任意会话驱动；用户（个人资料）或管理员（用户页）可登出单个浏览器，其下次请求即结束，含记住我 |
| 登录有效期 | 一次登录最多 7 天，一直在用也一样（登录安全里可设 1–90 天）。到期后页面提示重新登录，会话还能再用 30 分钟，用来做完手上的事；用任何方式登录后都会回到原来的页面 |
| 新浏览器告警 | 长效 `known_device` Cookie（仅存其 SHA-256，按用户）标记账户用过的浏览器；在其他浏览器登录会记 `login.new_device` 并通知所有者。登出该浏览器会遗忘；处处登出或重置密码会遗忘除当前操作浏览器外的全部 |
| 登录 | 限流；蜜罐字段（`website`）；默认开启验证码（自托管隐形 ALTCHA；经 `CAPTCHA_*` 可 Turnstile/hCaptcha 或 `off`）；TOTP 2FA 与恢复码（密码、社交、通行密钥），`AUTH_REQUIRE_TWO_FACTOR=true` 时所有账户必须 |
| 邮箱验证 | 控制台模块与个人 API 令牌需已验证地址；服务账户豁免 |
| API 令牌 | 密码（2FA 开启时加 `otp`；`AUTH_REQUIRE_TWO_FACTOR=true` 时未开 2FA 拒绝） |
| 通行密钥 | 个人资料上的 WebAuthn 凭证；登录页可选通行密钥登录 |
| 安全审计 | 独立 `security_logs` 记录登录/登出/2FA/通行密钥/模拟（默认保留 365 天，可配置） |
| 密码 | 创建/更新强度规则；静态哈希；可选 HIBP 泄露检查（`PASSWORD_BREACH_CHECK=hibp`） |
| 生产响应头 | `SecurityHeaders` 中间件：`nosniff`、`SAMEORIGIN`、Referrer-Policy、Permissions-Policy；**`APP_ENV=production` 时 HSTS + CSP** |
| 搜索引擎 | `NoIndex` 中间件：`/admin`、`/platform`、登录页、支付页、会员页面带 `X-Robots-Tag: noindex, nofollow`；其他访客页面默认也带，工作区在「设置 → 允许搜索引擎收录访客页面」开启后才可被收录 |
| 可信主机 | 自定义租户域名须登记；开启多租户时未知主机 404 |
| 可信代理 | `TRUSTED_PROXIES`（逗号分隔 CIDR 或 `*`），使 `r.IP()`、Secure Cookie 与 HTTPS URL 仅信任这些对等方的 `X-Forwarded-*` |
| IP 白名单 | Login security → IP 白名单（计划功能 `ip_allowlist`）。空列表 = 开放。有条目时，控制台页面与 `/api/v1` 要求客户端 IP/CIDR 匹配（否则 403）。访客 `/pay`、`/api/public/v1` 与渠道通知回调在名单外 |
| 模拟登录 | 平台租户详情可签发一次性会话链接；租户主机先确认，再显示带 **Exit impersonation** 的横幅。链接走缓存且短时有效；事件记入 `security_logs` |

对外暴露前请设置 `APP_ENV=production`、`APP_DEBUG=false`、强 `APP_KEY`、HTTPS `APP_URL`，以及共享 `CACHE_STORE`（database/redis）。生产启动（`prodguard`）拒绝 `APP_DEBUG=true`、空 `APP_KEY`、file/array 缓存或会话驱动，以及不完整的多租户主机配置。在 nginx/ALB 后将 `TRUSTED_PROXIES` 设为代理网段（仅当负载均衡器覆盖客户端 `X-Forwarded-For` 时才用 `*`）——否则白名单与限流会看到代理地址。设置 `PASSWORD_BREACH_CHECK=hibp`，使创建/重置/导入拒绝已知泄露库中的密码（k-匿名；需出站 HTTPS；API 失败时 fail open）。

### IP 白名单

每个控制台（平台库与各租户库）各自有 `ip_allowlist_entries`。计划包含 `ip_allowlist`（默认 enterprise）时在 **Login security** 编辑。中间件 `middleware.IPAllowlist` 作用于已登录控制台路由与 `/api/v1`；**不**作用于 `Console.Public` / `PublicAPI`、登录/注册/重置，以及 `Module.OpenWeb` 支付通知。空表保持开放，以便把自己锁在外后可用数据库清行恢复。

## 二进制部署

将编译好的二进制与下列内容放在一起：

- `.env`（或进程环境变量）
- `public/`，含 `npm run build` 生成的 `public/build/`
- 可写 `storage/`（或通过 `FILES_DISK` / `PUBLIC_FILES_DISK` / `TENANT_BACKUP_DISK` 使用共享 S3 盘）

视图与迁移已嵌入；服务器上不需要 `resources/`。若进程不在该目录启动，设置 `APP_BASE_PATH`。二进制不在同机本地反向代理后时，用 `SERVER_HOST=0.0.0.0`（及 `SERVER_PORT`）监听。除非控制台必须共享 Cookie，否则保持 `SESSION_DOMAIN` 为空。

平台 **维护**（`/platform/ops`）仅为白名单：清缓存、重启队列、只读迁移状态表。没有自由输入命令框；部署时的 `migrate` / `db:seed` 仍在服务器执行。**系统检查** 页运行就绪探测并展示错误详情与耗时、投递一条探测任务确认 worker 能跑任务、对每个已启用的平台邮件服务器做登录测试（不发信），并检查 `APP_URL` 可用于回调；不改变平台状态。**服务器** 页用于开关[服务器监控](observability.md#服务器监控-不依赖-prometheus)。

## 可观测性

错误、追踪与 Prometheus `/metrics` 均为可选且仅通过环境变量配置。在收集器就绪前保持为空；空 OTLP 端点不记录 span。

| 关注点 | 配置 |
|---------|--------|
| 错误 / 错误日志 | `plugins/sentry`：`SENTRY_DSN`（空 = 关） |
| 追踪（OTLP HTTP） | 框架 OpenTelemetry：`OTEL_EXPORTER_OTLP_ENDPOINT` 或 `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` |
| 指标 | `GET /metrics`；生产用 `METRICS_TOKEN` 保护 |

本地 Jaeger + Prometheus + Grafana 与完整生产清单：[observability.md](observability.md)。

生产配方（Jaeger / Grafana Tempo / 任意 OTLP 收集器）。保留约 10% 的源头 trace；仅在预发需要全量请求时取消采样器：

```ini
OTEL_SERVICE_NAME=laravel-go-admin
OTEL_EXPORTER_OTLP_ENDPOINT=https://otel.example.com:4318
OTEL_TRACES_SAMPLER=parentbased_traceidratio
OTEL_TRACES_SAMPLER_ARG=0.1
METRICS_TOKEN=long-random-secret
```

Sentry 追踪请设置完整 traces URL 与 auth 头，而不是基础 endpoint（见框架 `tracing.md` 的 Sentry 一节）。若同时要 issue，配合 `SENTRY_DSN`；两条管道相互独立。

## API

| 控制项 | 默认 |
|---------|---------|
| 认证 | 个人访问令牌或 API 客户端密钥（`Bearer` / `X-API-Key`） |
| 作用域 | 公开作用域映射权限；`*` 在作用域层不受限 |
| 服务账户 | 仅作用域；不能创建用户拥有的行 |
| 配额 | 按租户计划限制（超出返回 429） |
| Webhook URL | 拒绝回环、私有、链路本地与云元数据目标（防 SSRF） |
| Webhook 正文 | HMAC-SHA256（`X-Webhook-Signature`） |

## 租户隔离

共享缓存键、限流键与存储路径**不会**被框架自动按租户作用域化。应用代码必须使用：

- `tenancy.Cache(ctx)`
- `tenancy.Key(ctx, …)`
- `tenancy.FilePath(ctx, …)` / 公开 URL 辅助函数

`go test ./tests/lint`（及 CI）在允许包之外阻止未作用域的 `cache` / 裸 `storage` / 非 `tenancy.Key` 的限流键。见 [tenancy.md](tenancy.md)。

## 数据保留

- 操作日志在平台与各租户上每日裁剪（见调度命令）。默认：操作日志 90 天、安全日志 365 天；均可在登录安全中修改。
- 安全审计日志也可排队异步 CSV 导出（与操作日志相同模式）。
- 操作/安全日志 CSV 导出有上限（当前同步 5 000 行；排队操作日志导出最多 50 000），且需 `logs.view` / `security.view`。
- 排队的操作日志导出与同步下载使用相同的 `from`/`to`/`tz` 筛选。

## 报告

若发现影响租户隔离、认证或 RCE 的漏洞，请私下联系维护者，勿公开提 issue。