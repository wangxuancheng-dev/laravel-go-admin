# Roadmap

## Done

- RBAC tenant console: users, roles, operation logs, server-filtered menus
- Declarative in-process modules (`internal/module`), self-contained `articles` sample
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
- API client keys with bearer/`X-API-Key` auth and permission scopes
- Admin UI for API tokens, API clients, and usage (metering)
- Forgot / reset password (web + `/api/v1`); email verification notice/resend/verify
- Optional self-registration (`AUTH_REGISTER`) and platform invite links
- Tenant plans + feature flags; trial / plan expiry fields; plan-gated backups and impersonation
- Impersonation: API token or one-time session login link
- Optional app-level backup encryption; security headers (CSP/HSTS in production); login honeypot
- Day+timezone operation-log filters; metering counters + usage page

## Next

- Full billing provider integration (Stripe etc.)
- CAPTCHA provider (Turnstile/hCaptcha) beyond honeypot
- 2FA / WebAuthn
- Webhooks and outbound events
- Per-tenant API rate quotas beyond plan flags
