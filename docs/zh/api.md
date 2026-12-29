# HTTP API

管理 UI 使用 Inertia（会话 Cookie）。移动应用与其他客户端使用 **`/api` 下无状态 JSON API**。

| 层 | 路径 | 面向 | 认证 | 限制 | 注册于 |
|-------|------|-----|------|--------|---------------|
| 控制台页面 | 租户 `/admin/…`、平台 `/platform/…` | 员工 | 会话 | 权限、模块计划功能 | `Console.Routes` |
| 集成 API | `/api/v1/…` | 集成、脚本、员工应用 | 令牌或 API 客户端密钥 | 计划功能 `api`、计划配额、IP 白名单 | `Console.API`、`Module.SharedAPI` |
| 公开页面 | 租户域名上 `/`（首页）与 `/<module prefix>/…` | 访客、客户 | 无（或模块自有客户账户；会员用 `/members/login`） | 每 IP 每分钟 120 次、模块计划功能；无配额、无 IP 白名单 | `Console.Public`；首页在 `routes/web.go` |
| 公开 API | `/api/public/v1/…` | 访客、客户 | 无（或模块自有客户账户） | 同公开页面 | `Console.PublicAPI` |
| 入口 | 登录、注册、重置密码、签发令牌 | 尚未登录 | 各自独立 | 登录锁定 | `routes/web.go`、`routes/api.go` |
| 开放 Web 回调 | 支付通知 / Stripe Webhook | 支付方 | 签名（+ CSRF 例外） | 无（在 IP 白名单外） | `Module.OpenWeb` + `Module.CSRFExcept` |

面向访客的功能**绝不**调用 `/api/v1`：浏览器里的令牌是员工凭证，任何人可复制，且每次页面浏览都会消耗租户配额。其客户也不是 `users`（会计入计划用户数上限）；需要客户登录的模块维护自有账户。公开路由只暴露可公开内容，能用 `tenancy.Cache` 则缓存，且绝不写入员工数据。

## 公开支付与访客 API

在**租户**主机上（非平台），已启用的收款方式无需员工认证即可访问。它们在 IP 白名单与计划的 `/api/v1` 配额之外；各组约每 IP 每分钟 60–120 次限流。细节见 [modules.md](modules.md)（支付 / 订单）。

| 面 | 路径 | 作用 |
|---------|------|------|
| 支付页 | `GET /pay` | Inertia 表单：选已启用收款方式、金额、可选银行 |
| 收款方式 | `GET /api/public/v1/payments/methods` | 已启用收款方式的 JSON 列表 |
| 发起收款 | `POST /api/public/v1/payments/collect` | 创建收款支付（响应含渠道参数 / 跳转 URL） |
| 创建订单 | `POST /api/public/v1/orders` | 存订单并打开收款（`source`、`source_id`、整币 `amount`、可选 `metadata`） |
| 订单状态 | `GET /api/public/v1/orders/{number}` | 报告订单 / 支付状态 |

渠道代付与退款留在员工控制台路由。渠道回调走 `/payments/{provider}/notify`（`Module.OpenWeb`），不是 `/api/public/v1`。

## 版本

| 路径 | 作用 |
|------|------|
| `GET /api/version` | 框架 + 应用（`VERSION` 文件）探测（无版本号） |
| `GET /api/v1/openapi.json` | OpenAPI 3 文档（无需认证；单一来源 `handlers/openapi/openapi.yaml`） |
| `GET /api/public/v1/openapi.json` | 访客 API 的 OpenAPI 3 文档，在租户域名上（`handlers/openapi/public.yaml`） |
| `/api/v1/*` | 带版本的应用 API |

每个 `/api/v1` 响应包含 `X-API-Version: v1` 与 `X-API-Changelog: /docs/api-changelog.md`。见 [api-changelog.md](api-changelog.md)。

## 认证

### 个人访问令牌

1. `POST /api/v1/tokens`，正文 `{ "email", "password", "name?", "expires_in?" }`
2. 调用时使用 `Authorization: Bearer <token>`
3. 管理：`GET /api/v1/tokens`、`DELETE /api/v1/tokens/current`、`DELETE /api/v1/tokens/{id}`

### API 客户端密钥（服务端到服务端）

1. 具 `api.manage` 的已认证用户创建客户端：`POST /api/v1/clients` `{ "name", "scopes?", "service?", "allowed_ips?" }`
2. 明文密钥（`ck_…`）**仅返回一次**
3. 使用 `Authorization: Bearer ck_…` 或 `X-API-Key: ck_…`
4. `service: true` 创建**租户服务账户**（无真人用户）；否则客户端以其所有者用户身份行动
5. `scopes` 为逗号分隔的公开作用域（见下），或 `*`
6. 服务账户在作用域允许时可**更新/删除**用户拥有的记录，但**不能创建**（无 `user_id`）；创建请用绑定用户的客户端
7. `allowed_ips`（逗号分隔 IP 或 CIDR，空 = 任意）限制密钥可用来源；`PUT /api/v1/clients/{id}` `{ "allowed_ips" }` 可改。正确密钥来自其他地址得 403 并记 `api_client.ip_denied` 安全日志（客户端、方法、路径、所见地址；每客户端每地址每分钟最多一条）。客户端列表展示各客户端近一周内最新拒绝地址。在代理后设置 `TRUSTED_PROXIES`，否则所有调用方看起来像代理
8. `DELETE /api/v1/clients/{id}` 吊销密钥

### 公开作用域

模块声明其作用域（`Module.APIScopes`）；内置如下：

| 作用域 | 权限 |
|-------|-------------|
| `articles:read` | `articles.view` |
| `articles:write` | 文章 view/create/update/delete/manage |
| `tasks:read` | `tasks.view` |
| `tasks:write` | 任务 view/create/update/delete |
| `users:read` / `users:write` | 用户 view / manage |
| `roles:read` | `roles.view` |
| `logs:read` | `logs.view` |
| `security:read` | `security.view` |
| `media:read` / `media:write` | `media.view` / `media.view`+`media.manage` |
| `usage:read` | `usage.view` |
| `settings:read` | `settings.view` |
| `privacy:reveal` | `privacy.reveal`（工作区开启脱敏时仍返回完整手机号和邮箱） |
| `settings:write` | `settings.view`、`settings.manage` |
| `webhooks:manage` | `webhooks.manage` |
| `app-builds:run` | `platform.app_builds.run`（平台控制台，未开多租户时为唯一的控制台；领取 App 打包任务并读取签名密钥，仅供打包机使用） |

字典查询使用权限 `dictionaries.view`（尚无公开作用域别名）。

为已开启 2FA 的用户签发个人访问令牌时，在 `POST /api/v1/tokens` 中包含 `"otp": "<code>"`。失败次数计入与登录页相同的锁定，受工作区登录安全策略约束。`AUTH_REQUIRE_TWO_FACTOR=true` 时，未配置 2FA 的用户在控制台完成前对 `otp` 得 422；其已有令牌仍可用。

## 配额

对已认证 `/api/v1` 调用的限制（超出返回 429），在平台 → 权益中按计划设置。每分钟限额按每个令牌或 API 客户端密钥计，避免一个失控集成拖垮其他；每日限额为整个租户。公开路由不计入。

| 计划 | 每分钟，每令牌 | 每天，每租户 |
|------|------------|---------|
| free | 60 | 50 000 |
| pro | 120 | 500 000 |
| enterprise | 600 | 无限制 |

## 重置密码

| 方法 | 路径 |
|--------|------|
| `POST` | `/api/v1/forgot-password` |
| `POST` | `/api/v1/reset-password` |

## 受保护资源

按资源概览。完整操作列表及参数见 `GET /api/v1/openapi.json`（`handlers/openapi/openapi.yaml`）；已注册 `/api/v1` 路由若未出现在 OpenAPI 中，或文档的查询、请求体、响应字段与应用实际读取和返回的不一致，特性测试会失败（`tests/feature/openapi_contract_test.go`；新增接口要加进该测试）。

| 方法 | 路径 | 权限 |
|--------|------|------------|
| `GET` | `/api/v1/me` | 已认证（服务账户返回 `service: true`） |
| `GET` | `/api/v1/notifications` | 已认证 |
| `POST` | `/api/v1/notifications/{notification}/read`、`/notifications/read-all` | 已认证 |
| `GET` | `/api/v1/users`、`/users/{id}` | `users.view`（`GET` 列表为游标分页；见 changelog） |
| `GET` | `/api/v1/roles`、`/roles/{id}` | `roles.view` |
| `GET`/`POST`/`PUT`/`DELETE` | `/api/v1/clients…` | `api.manage` |
| `GET`/`POST`/`DELETE` | `/api/v1/webhooks…` | `webhooks.manage` + 计划功能 `webhooks` |
| `GET` | `/api/v1/usage` | `usage.view` |
| `GET` | `/api/v1/operation-logs?from=&to=&tz=` | `logs.view` |
| `GET` | `/api/v1/operation-logs/export?from=&to=&tz=` | `logs.view`（CSV 下载，最多 5 000 行） |
| `GET` | `/api/v1/security-logs?from=&to=&tz=&event=&email=` | `security.view` |
| `GET` | `/api/v1/security-logs/export?…` | `security.view`（CSV，最多 5 000 行） |
| `GET`/`PUT` | `/api/v1/settings` | `settings.view` / `settings.manage` |
| `GET`/`PUT` | `/api/v1/settings/watermark` | `settings.view` / `settings.manage` + 计划功能 `media_protect` |
| CRUD | `/api/v1/articles…` | `articles.*` + 计划功能 `articles`（仅租户；还需 `api`；列表游标分页，`?category=<id>` 收窄；每篇文章带 `category`） |
| `GET` | `/api/v1/article-categories` | `articles.view`（按顺序，含 `articles_count`） |
| CRUD | `/api/v1/tasks…` | `tasks.*` + 计划功能 `tasks`（仅租户；还需 `api`；列表游标分页） |
| `GET`/`POST`/`PUT`/`DELETE` | `/api/v1/media…` | `media.view` / `media.manage`（`GET` 游标分页；见 changelog） |
| `GET` | `/api/v1/media-folders` | `media.view` |
| CRUD | `/api/v1/members…` | `members.view` / `members.manage` + 计划功能 `members`（仅租户；列表游标分页；更新时空 `password` 保留当前密码） |
| `GET` | `/api/v1/dictionaries/{code}` | `dictionaries.view` + 计划功能 `dictionaries`（仅租户；当前启用的项） |

## Curl 示例

签发个人访问令牌，再调用受保护端点：

```bash
# 1) 签发令牌
curl -s -X POST "$APP_URL/api/v1/tokens" \
  -H 'Content-Type: application/json' \
  -d '{"email":"admin@example.com","password":"Admin123","name":"cli"}'

# 2) 当前用户
curl -s "$APP_URL/api/v1/me" -H "Authorization: Bearer $TOKEN"

# 3) 工作区设置
curl -s "$APP_URL/api/v1/settings" -H "Authorization: Bearer $TOKEN"
curl -s -X PUT "$APP_URL/api/v1/settings" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"site_name":"Acme","support_email":"help@acme.test","default_timezone":"UTC"}'

# 4) 操作日志 CSV
curl -s "$APP_URL/api/v1/operation-logs/export?tz=UTC" \
  -H "Authorization: Bearer $TOKEN" -o operation-logs.csv
```

使用 API 客户端密钥时，用 `Authorization: Bearer ck_…` 或 `X-API-Key: ck_…`，并请求如 `settings:read,logs:read` 等作用域。

## Webhook

出站 POST 发送 JSON `{ event, payload, delivered }`，带头：

- `X-Webhook-Event`
- `X-Webhook-Signature: sha256=<hmac hex of raw body>`

事件包含 `article.*`、`task.*`、`user.created`。

端点 URL 须为 `http`/`https`，且解析结果不得为回环、RFC1918、链路本地或云元数据地址（创建时与投递时各检查一次）。最近投递（状态、尝试次数、HTTP 码、错误）显示在 Webhook 管理页；失败行可重试。**发送测试**在端点上排队一条 `webhook.test` 事件（载荷 `{ webhook_id, test: true }`），与其订阅的事件无关，便于接收方先校验 URL 与签名。

## 设计规则

- 领域逻辑在 `actions/`；处理器负责校验、授权、返回 JSON
- 时间戳为 UTC
- 令牌/客户端/用量/Webhook 的 Web UI 在 `/admin/api-tokens`、`/admin/api-clients`、`/admin/usage`、`/admin/webhooks`