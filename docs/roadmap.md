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

- Announcements (`modules/announcements`): in-tenant posts (Markdown with `media.SyncUsages`, pinning, per-user read state, `announcement.published` notifications to users who can read them) and platform broadcasts (`/platform/announcements`) that a queued `Broadcast` job copies into every tenant, keeps in sync and notifies once
- Workspace logo (settings + crop on upload, login/sidebar, `media.SyncIDs`) and optional logo overlay on image watermarks
- Richer Stripe catalog: platform add-ons (`plan_addons`, Platform → Add-ons) bought together with a plan as extra checkout line items, `tenant_addons` kept in sync from subscription webhooks (the base plan is the item priced as a plan, the rest are add-ons); tenant invoices page (`/billing/invoices`, `billing.view`) through the payment provider's `Invoices` hook; `STRIPE_AUTOMATIC_TAX=true` turns on Stripe Tax at checkout

- Scheduled tasks page (platform console, System): the scheduler's tasks (`commands.Tasks`) with frequency, last run time, duration and result, plus a manual "Run now" for operators who manage tenants; runs are stored in `scheduled_task_runs` (90 days)
- Health and metrics on `Routes.Bare` (no session, CSRF, host check or IP allowlist): `/up` and `/healthz` liveness, `/readyz` checking the database, queue and storage (503 with per-check status), and Prometheus `/metrics` (`http_requests_total` by route pattern, `queue_jobs` backlog and `tenants` by status refreshed by the `metrics-refresh` tick; optional `METRICS_TOKEN` bearer); the Docker Compose `app` service health-checks `/readyz`
- Sentry plugin (`plugins/sentry` + `modules/sentry`): with `SENTRY_DSN` set, server errors open issues through the report hook and error log lines are sent, tagged with the request ID; empty DSN is a no-op. OpenTelemetry traces use the framework's `OTEL_*` variables (documented in `.env.example`)
- Discoverable passkeys: registration requires a resident key; login supports conditional mediation / autofill (`POST /passkeys/login/conditional-options` + `username webauthn` on the email field) while the email + button path remains

## Next

### Plugins

Follow the layout of `plugins/feishu` and `plugins/smtp`.

- WeCom / DingTalk: login + bot notification channel (mirror the feishu plugin), completing the three major Chinese IMs
- SMS (Aliyun / Tencent Cloud): notification channel for SMS code login, password reset and alerts
- Aliyun OSS / Tencent COS: storage driver; S3-compatible mode works today through the S3 disk, so a native plugin only for native signing or CDN auth
- WeChat Pay / Alipay as dedicated plugins where needed; more JustPay-like channels as `plugins/payagg` drivers. Optional refund/reconciliation capabilities; wallet / top-up UI on top of payments collect + payout events.

## Later

- Optional Reverb fan-out beyond SSE
- Generated SDKs from OpenAPI
- Plugin marketplace (source-level, install means rebuild and redeploy): extract the `internal/module` hooks and the foundation APIs plugins use into a public SDK module so a plugin can ship its package, app module and frontend sections from its own repository; `plugin:install` / `plugin:remove` commands that do the steps in `docs/plugins.md` (go.mod, the `bootstrap` line, frontend files, env vars); signing or review before listing third-party plugins, since they run in-process with full access. Start after the WeCom, DingTalk and SMS plugins have settled the hooks
