# Roadmap

## Done

- Passkey login shares TOTP challenge with password/social; email verification gates console modules + personal API tokens; API quota feature tests; production `prodguard`; OpenAPI single source; richer `make:module` scaffold
- RBAC tenant console: users, roles, operation logs, server-filtered menus
- Declarative in-process modules (`internal/module`), self-contained samples (articles, tasks, settings, media, billing, dictionaries)
- Dual console + database-per-tenant lifecycle, backups, tenant-aware queues
- API tokens/clients, scopes, quotas, webhooks, metering, notifications
- Settings, CSV + async exports/imports, Docker Compose, docs/CONTRIBUTING
- TOTP 2FA, invisible ALTCHA captcha on by default (login + register; Turnstile/hCaptcha optional), Stripe checkout/portal/webhooks
- Security audit logs with day/event/email filters + CSV export
- Login security console (password/lockout policy + IP allowlist)
- Plans as data (Platform → Plans: name, Stripe price, sold at checkout or not; new plans start from an existing one) and editable entitlements (platform matrix + tenant “My plan”)
- Social / OIDC login (`auth/social` + optional custom OIDC env)
- OpenAPI 3 covering mounted `/api/v1` routes (`handlers/openapi/openapi.yaml`)
- WebAuthn / passkeys (register on profile, sign-in on login)
- Release quality: `VERSION`, `upgrade:check`, CI migrate+seed smoke, tag release workflow
- Async operation-log exports honor `day`/`tz` filters
- Impersonation banner + exit; post-create tenant name/domains edit
- `make:module` scaffold CLI; webhook/API-client secret rotation
- Queued security-log exports; configurable log retention; editable API quotas
- Platform: re-point a suspended tenant's database, plan trial/expiry dates, retry failed operations with a full history, tenant notes and tags, cross-tenant API usage top 10, Stripe customer links, database probes, tenant list CSV export, alerts on failed tenant operations, plan-ending filter and reminders
- Plan feature gates declared by modules (`Module.Features`) hide menus and block routes; plan limits, API scopes and notification events declared by modules too (`Module.Limits`, `Module.APIScopes`, `Console.Notifications`); list empty-state helper; dictionary item actions via `RecordActions`
- Durable workflow sample (`demo.ping`) + `workflow:demo` command and workflow tables migration
- Per-tenant S3/MinIO disks (platform-configured, encrypted; `migrate_storage` copies shared-disk objects)
- Departments (a tree; one per user) and role data scopes (all / department and below / department / own) applied to users, articles and tasks via `authz.Visible`
- Plugins install and remove by one line: each is a package (`plugins/<name>`) plus an app module (`modules/feishu`, `modules/smtp`) wired in through `internal/module` hooks, page sections and translations kept beside the Go code in `modules/<name>`, feature tests beside the module, and a lint that keeps the rest of the app from naming a plugin
- Telegram plugin: team alerts to a workspace's own bot and chat (Settings) and to the operators' chat (`TELEGRAM_BOT_TOKEN`, `TELEGRAM_CHAT_ID`); `TELEGRAM_API_URL` for a self-hosted Bot API server or relay
- Group alerts by type: each alert carries its type (`Console.GroupAlerts`), and Feishu and Telegram send each type to a group of its own or the default one, for workspaces (Settings) and operators (`FEISHU_BOT_WEBHOOKS`, `TELEGRAM_CHAT_IDS`); group alerts are queued, and an unknown alert type in env stops the app starting
- Shared payment core (`modules/payments`) with `Module.PaymentProviders`; Stripe extracted as `plugins/stripe` + `modules/stripe`; billing checkout/portal go through the core; `/payments/{provider}/notify` unified callback (legacy `/stripe/webhook` kept)
- Payment aggregator (`plugins/payagg` + `modules/payagg`): Ocean / JustPay as the first driver (collect, payout, query, balance, payout confirm); more similar channels add a driver, not a new plugin
- Payment credentials + products (platform and tenant), platform grants products to tenants (`tenant_payment_products`), tenant C-end offerings, platform bank codes for VN channels that need them (Ocean maps `VN_VCB` → `VCB`; other currencies skip mapping); public `/pay` and `/api/public/v1/payments/*` for enabled methods

## Done (continued)

- WeChat Pay and Alipay plugins (`plugins/wechatpay` + `modules/wechatpay`, `plugins/alipay` + `modules/alipay`): CNY collect (native/JSAPI/H5 / page/wap/QR), notify, query, and `PaymentProvider.Refund`
- DingTalk and WeCom plugins: OAuth login + signed group bots (mirror Feishu)
- Announcements (tenant + platform broadcast), workspace logo / watermark overlay
- Richer Stripe catalog: add-ons, invoices UI, `STRIPE_AUTOMATIC_TAX`
- Scheduled tasks page; `/healthz` `/readyz` `/metrics`; Sentry + OTEL env; discoverable passkeys
- SMS plugin (Aliyun / Tencent): login and password-reset codes, alerts, `Module.GuestRoutes`
- C-end orders (`modules/orders`) settled by `payments.Paid`/`Failed`
- Billing renewal via payment products (`pay_amount` / `pay_currency` / `pay_days` + `billing.Renew`)
- Payment refunds / reconcile admin (`payment_refunds`, `/payments`) and wallet ledger (`modules/wallet`)
- Aliyun OSS / Tencent COS as S3-compatible disks (`Module.Configure`)
- Reverb docs (`docs/realtime.md`); `openapi:sdk`; `plugin:install` / `plugin:remove`

## Next

- More `payagg` channel drivers as customers need them (Ocean stays without native refund until the aggregator documents it)
- WeChat / Alipay statement download and refund notify webhooks
- Twilio-shaped SMS driver; third-party plugin signing / review for a public marketplace
