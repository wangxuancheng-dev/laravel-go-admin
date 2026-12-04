# Security defaults

This document describes what the admin ships with out of the box. It is not a penetration-test report.

## Web console

| Control | Default |
|---------|---------|
| Session auth | Cookie session (`SESSION_DRIVER`, typically `database`) |
| CSRF | Framework session CSRF on mutating form routes |
| RBAC | `authz.Permission` middleware; menus filtered server-side |
| Cross-tenant sessions | Session bound to console/tenant; cookies do not cross hosts |
| Login | Rate limited; honeypot field (`website`); optional Turnstile/hCaptcha (`CAPTCHA_*`); TOTP 2FA with recovery codes |
| API tokens | Password (+ `otp` when 2FA enabled) |
| Passkeys | WebAuthn credentials on profile; optional sign-in from login page |
| Security audit | Separate `security_logs` for login/logout/2FA/passkey/impersonation (default 365-day retention, configurable) |
| Passwords | Strength rules on create/update; hashed at rest |
| Production headers | `SecurityHeaders` middleware: `nosniff`, `SAMEORIGIN`, Referrer-Policy, Permissions-Policy; **HSTS + CSP** when `APP_ENV=production` |
| Trusted hosts | Custom tenant domains must be registered; unknown hosts 404 when tenancy is on |

Set `APP_ENV=production`, `APP_DEBUG=false`, a strong `APP_KEY`, HTTPS `APP_URL`, and a shared `CACHE_STORE` (database/redis) before exposing the app.

## API

| Control | Default |
|---------|---------|
| Auth | Personal access tokens or API client keys (`Bearer` / `X-API-Key`) |
| Scopes | Public scopes map to permissions; `*` is unrestricted by the scope layer |
| Service accounts | Scopes-only; cannot create user-owned rows |
| Quotas | Per-tenant plan limits (429 when exceeded) |
| Webhook URLs | Reject loopback, private, link-local, and cloud metadata targets (SSRF) |
| Webhook body | HMAC-SHA256 (`X-Webhook-Signature`) |

## Tenancy isolation

Shared cache keys, rate-limit keys, and storage paths are **not** automatically tenant-scoped by the framework. Application code must use:

- `tenancy.Cache(ctx)`
- `tenancy.Key(ctx, …)`
- `tenancy.FilePath(ctx, …)` / public URL helpers

`go test ./tests/lint` (and CI) blocks unscoped `cache` / bare `storage` / non-`tenancy.Key` rate keys outside the allowed packages. See [tenancy.md](tenancy.md).

## Data retention

- Operation logs are pruned daily on the platform and every tenant (see scheduled commands). Defaults: 90 days for operation logs, 365 for security logs; both are editable under Login security.
- Security audit logs can also be queued as async CSV exports (same pattern as operation logs).
- CSV export of operation / security logs is capped (currently 5 000 sync rows; queued operation-log exports up to 50 000) and requires `logs.view` / `security.view`.
- Queued operation-log exports honor the same `day`/`tz` filters as the sync download.

## Reporting

If you find a vulnerability that affects tenant isolation, auth, or RCE, contact the maintainers privately instead of filing a public issue.
