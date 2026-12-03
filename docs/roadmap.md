# Roadmap

## Done

- RBAC tenant console: users, roles, operation logs, server-filtered menus
- Declarative in-process modules (`internal/module`), self-contained `articles`, `tasks`, `settings`, `media`, `billing` samples
- Dual console + database-per-tenant: resolution, provisioning with first admin, suspend/resume
- Session guard against cross-tenant cookies; encrypted tenant database URLs
- Tenant-aware queue: jobs declare `tenancy.Job` / `tenancy.PlatformJob`, checked at boot
- Platform operators: users/roles/logs in the platform console, `viewer` role, `admin:create`
- Queued tenant operations with history: migrate, backup, restore, delete (`tenants:migrate` for all)
- Trusted hosts for custom tenant domains
- Daily operation-log pruning on the platform and every tenant
- Backups on any filesystem disk (local, S3, R2, MinIO) with per-tenant retention and optional daily backups
- Cached host → tenant resolution, cleared on status, database and domain changes
- Privilege checks: users can only grant roles and permissions they hold; only admins manage admins
- Tenant-scoped cache keys, rate limits and file paths (`tenancy.Cache`, `Key`, `FilePath`)
- Tenant connection pools that close when idle; atomic Postgres restore; locked `tenants:migrate` with `--queue`
- Chinese / English UI with translated validation messages, confirm dialogs, mobile navigation, frontend tests
- Stateless `/api/v1` personal access tokens (issue / list / revoke / expiry); `/me`, users, roles, articles, logs
- API client keys with bearer/`X-API-Key` auth, public scopes contract, and tenant service accounts
- Admin UI for API tokens, API clients, usage (metering), webhooks, notifications, and profile
- Forgot / reset password (web + `/api/v1`); email verification notice/resend/verify
- Optional self-registration (`AUTH_REGISTER`) and platform invite links
- Tenant plans + feature flags; trial / plan expiry fields; plan-gated backups and impersonation
- Impersonation: API token or one-time session login link
- Optional app-level backup encryption; security headers (CSP/HSTS in production); login honeypot
- Day+timezone operation-log filters; metering counters + usage page
- Outbound webhooks with HMAC delivery job, delivery log + retry UI, and SSRF URL guards
- Per-tenant API quotas by plan; `X-API-Version` / changelog headers
- In-app notifications with header bell unread badge; profile / email / password / avatar (public URL) / sessions
- Settings sample module; operation-logs CSV export; CONTRIBUTING / security docs
- TOTP 2FA + recovery codes; Turnstile/hCaptcha hooks; Stripe checkout/portal/webhooks
- Async CSV exports; media library + chunked upload; `slow` queue; SSE unread stream + notification preferences
- Audit change diffs on roles/settings; dashboard onboarding; Docker Compose full stack

## Next

- WebAuthn / passkeys alongside TOTP
- Stronger CAPTCHA UX (invisible widgets, failed-challenge analytics)
- Richer Stripe catalog (add-ons, invoices UI, tax)

## Later

- OpenAPI / SDK generation for `/api/v1`
- SSO / OIDC for platform and tenant consoles
- Optional realtime channel fan-out via Reverb for notifications beyond SSE
