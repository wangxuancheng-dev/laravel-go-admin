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

## Next

- Richer Stripe catalog (add-ons, invoices UI, tax)
- Discoverable passkeys (conditional UI / autofill)
- Announcements: platform-wide (all tenants) and in-tenant scopes, read state and pinning; reuse notifications and `media.SyncUsages`
- Workspace logo and branding: id-based media usage sync (`modules/media/usages.go`) plus logo watermark; login page and sidebar show the tenant's own logo and name
- Scheduled tasks page (platform console): read-only list of scheduled tasks with last run time and result, plus a manual trigger
- Health and metrics: `/healthz` and `/readyz` checking database, queue and storage; Prometheus metrics (request count, queue backlog, tenant count) for K8s and monitoring

### Plugins

Follow the layout of `plugins/feishu` and `plugins/smtp`.

- WeCom / DingTalk: login + bot notification channel (mirror the feishu plugin), completing the three major Chinese IMs
- SMS (Aliyun / Tencent Cloud): notification channel for SMS code login, password reset and alerts
- Aliyun OSS / Tencent COS: storage driver; S3-compatible mode works today through the S3 disk, so a native plugin only for native signing or CDN auth
- WeChat Pay / Alipay: payments for Chinese customers; billing is tied to Stripe, so extract a payment interface first, one plugin per provider behind a `Module.PaymentProviders` hook. Billing keeps plans, subscription state, invoices and activation; a provider plugin only creates payments, verifies callbacks, queries and refunds. Design the interface against Stripe, WeChat Pay and Alipay together, since they differ enough to cover most providers:
  - Checkout returns one of a redirect URL, a QR code or client-side parameters, and the page renders by kind
  - Billing runs the subscription cycle itself; providers need only one-off payments, with native subscriptions as an optional capability
  - Each provider registers its own callback route (`/payments/<name>/notify`) and turns a verified callback into a common paid / failed event for billing
  - Refunds (full or partial) and reconciliation are optional capabilities a provider declares; the console shows actions by capability
  - Amounts in the smallest currency unit plus a currency code
  - Billing, not each plugin, checks amounts and makes callbacks idempotent
  - Prefer an aggregator plugin (one plugin, many channels) over a plugin per minor provider; write dedicated plugins only where the aggregator falls short
- Sentry / OpenTelemetry: error and trace reporting, before launch

## Later

- Optional Reverb fan-out beyond SSE
- Generated SDKs from OpenAPI
- Plugin marketplace (source-level, install means rebuild and redeploy): extract the `internal/module` hooks and the foundation APIs plugins use into a public SDK module so a plugin can ship its package, app module and frontend sections from its own repository; `plugin:install` / `plugin:remove` commands that do the steps in `docs/plugins.md` (go.mod, the `bootstrap` line, frontend files, env vars); signing or review before listing third-party plugins, since they run in-process with full access. Start after the WeCom, DingTalk and SMS plugins have settled the hooks
