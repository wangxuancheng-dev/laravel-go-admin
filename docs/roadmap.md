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
- `make:module` scaffold CLI, with fields (`--fields`): migration, model, rules, list filters, CSV export, API routes, pages, translations and a feature test; webhook/API-client secret rotation
- Queued security-log exports; configurable log retention; editable API quotas
- Platform: re-point a suspended tenant's database, plan trial/expiry dates, retry failed operations with a full history, tenant notes and tags, cross-tenant API usage top 10, Stripe customer links, database probes, tenant list CSV export, alerts on failed tenant operations, plan-ending filter and reminders
- Plan feature gates declared by modules (`Module.Features`) hide menus and block routes; plan limits, API scopes and notification events declared by modules too (`Module.Limits`, `Module.APIScopes`, `Console.Notifications`); list empty-state helper; dictionary item actions via `RecordActions`
- Durable workflow sample (`demo.ping`) + `workflow:demo` command and workflow tables migration
- Per-tenant S3/MinIO disks (platform-configured, encrypted; `migrate_storage` copies shared-disk objects)
- Departments (a tree; one per user) and role data scopes (all / department and below / department / own) applied to users, articles and tasks via `authz.Visible`
- Plugins install and remove by one line: each is a package (`plugins/<name>`) plus an app module (`modules/feishu`, `modules/smtp`) wired in through `internal/module` hooks, page sections and translations kept beside the Go code in `modules/<name>`, feature tests beside the module, and a lint that keeps the rest of the app from naming a plugin
- Telegram plugin: team and operators' chats under Settings; `TELEGRAM_API_URL` for a self-hosted Bot API server or relay
- Group alerts by type: each alert carries its type (`Console.GroupAlerts`); Feishu / DingTalk / WeCom / Telegram / SMS route each type to its own destination or the default, for workspaces and operators (platform Settings); group alerts are queued
- Shared payment core (`modules/payments`) with `Module.PaymentProviders`; Stripe extracted as `plugins/stripe` + `modules/stripe`; billing checkout/portal go through the core; `/payments/{provider}/notify` unified callback (legacy `/stripe/webhook` kept)
- Ocean payment plugin (`plugins/ocean` + `modules/ocean`): collect, payout, query, balance, payout confirm; same independent shape as WeChat / Alipay / Stripe (reference for writing a payout channel; not installed)
- Payment credentials + products (platform and tenant), platform grants products to tenants (`tenant_payment_products`), tenant collect methods, platform bank codes (VN + CNY; Ocean maps `VN_*`; CN payout drivers add `CN_*` maps when needed); public `/pay` and `/api/public/v1/payments/*` for enabled methods

- WeChat Pay and Alipay: collect, notify, query, refund; async refund notify (`payments.ApplyRefundUpdate`); statement download via `PaymentProvider.Reconcile` / `payments.Statement`
- DingTalk and WeCom: OAuth login + signed group bots
- Announcements, workspace logo / watermark, Stripe add-ons / invoices / tax
- Scheduled tasks page; `/healthz` `/readyz` `/metrics`; Sentry + OTEL; discoverable passkeys
- SMS (Aliyun / Tencent / Twilio): gateway + login/reset flags and alert numbers in Settings; login and reset codes, alerts
- Visitor orders (console list pages by cursor; the match count is deferred, counted on the first page and reused by later pages of the same filters); billing renewal via payment products; refunds admin + wallet ledger (debits only on confirmed refunds)
- Aliyun OSS / Tencent COS disks; Reverb docs; CSV export/import progress via `events.CsvJobUpdated` (live props + poll fallback; safe when broadcast is off); `openapi:sdk`; `plugin:install` / `remove` / `sign` / `verify` with optional signature enforcement
- Statement match UI (`/admin/payments/statements`): download a channel bill for a day and pair rows with local payments/refunds (matched / amount or status mismatch / channel-only / local-only)
- Daily statement match, off by default per workspace, with alerts to people and group chats (`match-daily-statements`)
- Static plugin catalog ([docs/plugins-catalog.md](plugins-catalog.md)); no hosted marketplace / public SDK
- Tenant members admin MVP (`modules/members`): CRUD name / phone / email / note / status; plan feature + record limit; no visitor login yet
- Platform manual wallet adjust on a tenant (`/platform/tenants/{id}/wallet`): credit/debit with required reason; day-to-day top-up stays on payment channels
- Tenant deposit requests (`wallet_deposit_requests` on platform DB): tenant submits amount + optional bank ref; platform approves (credits once) or rejects; no fake payment row
- Tenant withdrawal requests (`wallet_withdrawal_requests`): pick an existing balance currency; platform approves (debits once, balance-checked) or rejects; wallet Top up dialog unifies online pay vs review
- Wallet requests accept proof from tenant media; platform reviewers can open the attachment and filter requests by tenant code prefix. Approval remains ledger-only.
- Tenant payout bank accounts: save receiving details and a default per currency; each withdrawal keeps its own copy even if the account changes. Account numbers are encrypted at rest and left out of operation logs.
- USDT-TRC20 and USDT-ERC20 ledger currencies: deposit transaction hash and withdrawal address, without chain confirmation or on-chain payout.
- Wallet + payment product min/max: reviewed deposits and withdrawals use workspace limits per currency and scale; channel collections and payouts use their product's limits.
- Tenant schema currency: `schema_version` fingerprint, list/detail migration status, dashboard needs-migration count, `tenants:status`
- Withdrawal approve-and-payout: optional payout product on platform approval creates a channel payout before debiting the ledger (crypto stays ledger-only)
- Multi-SMTP pools in platform and tenant Settings (round-robin / fail-over, dedupe host+port+username); `MAIL_MAILER` / `SMTP_*` stay the install mailer; layers stay separate (no cross merge)
- Visitor member sign-in: admin sets email + password on a member; public `/members/login` and `/members/account` on the tenant host (module session, not `users` / `auth.Session`); captcha + login rate limit; account name/password self-service; password change (admin or self) invalidates other device sessions via password fingerprint
- Member forgot/reset password (email link); member login success/failure in security logs (`via=member`); orders `member_id` + signed-in `/members/orders` and account purchase list; `reconcile-pending-payments` scheduled task (every five minutes)
- Member email self-registration (`/members/register`) with verification link before account/orders; admin-created members stay trusted/verified
- Signed-in browsers (`user_sessions`): profile and user pages list each browser with IP and last activity and sign out one; works on redis sessions and across remember-me restores; webhook endpoints can send a signed test event
- New-browser sign-in alert: a `known_device` cookie (hash kept per user in `known_devices`) tells a browser the account has used from one it hasn't; a sign-in on another browser logs `login.new_device` and notifies the owner. Signing a browser out, or signing out everywhere, forgets it. No GeoIP / country check yet

## Next

Ordered by priority. Markets: global, CN (mainland), intl (overseas). Size: S ≈ 1–2 days, M ≈ 3–5 days, L ≈ 1–2 weeks or more.

Member app (start once one tenant's app has passed sign-in, payment and notification checks on real phones):

- Build requests from tenants (global, M): a tenant fills in its app and asks for it in its own console; the platform reviews the first one, later updates build without a review, up to a daily limit; the package is downloaded from the same page and only the platform holds the signing key. A plan feature (`Module.Features`): when the plan ends, the listed app keeps working but can't be built again, and its key is kept. Builds by operators ignore the plan
- App overview (global, S): one platform page with every tenant's app, version and build status, and a button that rebuilds them all after the shell project changes
- Depending on the phone tests: WeChat in-app payment and phone makers' push channels (CN); iOS builds (need a Mac)

Foundation:

- Approval flows (global, L): today every request has a single review step. Generalize to multi-step, all/any-of approvers, hand over, reject, remind; modules declare approvable actions (`Module.Approvals`). Wallet adjust, refunds and withdrawals already take a second person (`modules/approvals`)

Enterprise identity:

- SAML SSO (intl, M): per-tenant IdP (Okta, Azure AD, Google Workspace), optional "SSO only" for a workspace
- Org sync from DingTalk / Feishu / WeCom (CN, M): departments and people into the department tree, leavers disabled; each in its own plugin
- SCIM provisioning (intl, M): IdP-driven create / disable / role changes; disabling calls `actions.SignOutEverywhere`
- LDAP / AD sign-in (global, M): a login provider that creates the account on first sign-in

Data protection and compliance:

- Field masking and field permissions (global, M): `modules/privacy` masks customers' phones, emails and bank accounts per workspace; still to do: permissions per field, and ID numbers once something stores them
- Personal data export and account deletion (intl GDPR, CN PIPL; M): for users and members; self-service ZIP export, deletion after a cooling-off period by anonymizing
- Audit log streaming and tamper evidence (intl, M): stream operation and security logs to a webhook / syslog / S3; each row carries the previous row's hash

Productivity:

- Command palette record search (global, S–M): modules provide results through `Module.Search`, filtered by `authz.Visible`
- Positions (CN, S): alongside departments; approval steps can target a position
- Scheduled report mail (global, S): weekly / monthly usage, orders and wallet summary to workspace admins as a `mails.Letter`
- More payment plugins as customers need them (Ocean stays without native refund until that API is documented)

## Later (only if needed)

- One account in several workspaces (intl SaaS, L): one email joins many tenants and switches between them; needs identity across tenant databases, so assess before starting
- Capped order count: the media library already counts up to 10,000 (`queryutil.CountUpTo`, shown as "10,000+"); switch the orders list to it when one tenant's orders reach tens of millions and its exact first-page `count(*)` takes seconds
- 商品目录: add a goods catalog only if a tenant must run an in-console shop
- Optional [go-pay/gopay](https://github.com/go-pay/gopay) as an HTTP/signing client inside a **new** payment plugin (通联 / 拉卡拉 / 抖音, …) when a customer needs that channel; do not rewrite existing WeChat / Alipay / Stripe / Ocean onto gopay
- Activities (per-tenant): admin rules → materialized `activity_windows` (second-precision); participation by time window; open/close via Redis `DelayUntil` + 5–10s Sweep fallback; one platform schedule entry, not per-rule cron/workflows
- OAuth2 authorization server for third-party apps: API clients and tokens cover today's needs

## Not planned

- Charts and history in the console: the server monitor (Maintenance → Servers) shows only the present; `/metrics` already feeds a provisioned Grafana dashboard (see [observability.md](observability.md))
- Online form, report or dashboard designers: large, and at odds with code-first self-contained modules; embed an existing BI tool if a customer needs one
