# Security defaults

This document describes what the admin ships with out of the box. It is not a penetration-test report.

## Web console

| Control | Default |
|---------|---------|
| Session auth | Cookie session (`SESSION_DRIVER`, typically `database`) |
| CSRF | Framework session CSRF on mutating form routes |
| RBAC | `authz.Permission` middleware; menus filtered server-side |
| Cross-tenant sessions | Session bound to console/tenant; cookies do not cross hosts |
| Signed-in browsers | Each sign-in keeps a `user_sessions` row (IP, browser, last activity), on every session driver; the user (profile) or an administrator (user page) can sign out one browser, which ends on its next request, remember-me included |
| Sign-in age | A sign-in lasts 7 days however active it is (login security, 1–90). The page then asks to sign in again and the session works for 30 more minutes to finish in; signing in, by any method, leads back to the page |
| New-browser alert | A long-lived `known_device` cookie (only its SHA-256 is stored, per user) marks browsers the account has used; a sign-in on any other browser logs `login.new_device` and notifies the owner. Signing a browser out forgets it, and signing out everywhere or resetting the password forgets all but the browser doing it |
| Login | Rate limited; honeypot field (`website`); captcha on by default (invisible self-hosted ALTCHA; Turnstile/hCaptcha or `off` via `CAPTCHA_*`); TOTP 2FA with recovery codes (password, social, and passkey), required for every account with `AUTH_REQUIRE_TWO_FACTOR=true` |
| Email verification | Console modules and personal API tokens require a verified address; service accounts are exempt |
| API tokens | Password (+ `otp` when 2FA enabled; refused without 2FA when `AUTH_REQUIRE_TWO_FACTOR=true`) |
| Passkeys | WebAuthn credentials on profile; optional sign-in from login page |
| Security audit | Separate `security_logs` for login/logout/2FA/passkey/impersonation (default 365-day retention, configurable) |
| Passwords | Strength rules on create/update; hashed at rest; optional HIBP breach check (`PASSWORD_BREACH_CHECK=hibp`) |
| Production headers | `SecurityHeaders` middleware: `nosniff`, `SAMEORIGIN`, Referrer-Policy, Permissions-Policy; **HSTS + CSP** when `APP_ENV=production` |
| Search engines | `NoIndex` middleware: `X-Robots-Tag: noindex, nofollow` on `/admin`, `/platform`, sign-in, the pay page and members' pages; other visitors' pages too, until the workspace turns on Settings → Let search engines list visitor pages (off by default) |
| Trusted hosts | Custom tenant domains must be registered; unknown hosts 404 when tenancy is on |
| Trusted proxies | `TRUSTED_PROXIES` (comma-separated CIDRs or `*`) so `r.IP()`, Secure cookies, and HTTPS URLs honour `X-Forwarded-*` only from those peers |
| IP allowlist | Login security → IP allowlist (`ip_allowlist` plan feature). Empty list = open. With entries, console pages and `/api/v1` require a matching client IP/CIDR (403 otherwise). Visitor `/pay`, `/api/public/v1`, and provider notify callbacks stay outside the list |
| Impersonation | Platform tenant detail can issue a one-time session link; the tenant host shows a confirm page, then a banner with **Exit impersonation**. Links are cache-backed and short-lived; events land in `security_logs` |

Set `APP_ENV=production`, `APP_DEBUG=false`, a strong `APP_KEY`, HTTPS `APP_URL`, and a shared `CACHE_STORE` (database/redis) before exposing the app. Production boot (`prodguard`) refuses `APP_DEBUG=true`, empty `APP_KEY`, file/array cache or session drivers, and incomplete tenancy host settings. Behind nginx/ALB, set `TRUSTED_PROXIES` to the proxy network (or `*` only if the load balancer replaces client `X-Forwarded-For`) — otherwise allowlists and rate limits see the proxy address. Set `PASSWORD_BREACH_CHECK=hibp` so create/reset/import reject passwords that appear in known breaches (k-anonymity; outbound HTTPS required; API failures fail open).

### IP allowlist

Each console (platform DB and each tenant DB) has its own `ip_allowlist_entries` rows. Edit them under **Login security** when the plan includes `ip_allowlist` (enterprise by default). Middleware `middleware.IPAllowlist` runs on signed-in console routes and on `/api/v1`; it does **not** run on `Console.Public` / `PublicAPI`, login/register/reset, or `Module.OpenWeb` payment notifies. An empty table leaves access open so you can recover after locking yourself out by clearing rows in the DB.

## Binary deploy

Ship the compiled binary next to:

- `.env` (or process environment)
- `public/` including `public/build/` from `npm run build`
- writable `storage/` (or shared S3 disks via `FILES_DISK` / `PUBLIC_FILES_DISK` / `TENANT_BACKUP_DISK`)

Views and migrations are embedded; you do not need `resources/` on the server. If the process does not start in that directory, set `APP_BASE_PATH`. Listen with `SERVER_HOST=0.0.0.0` (and `SERVER_PORT`) when the binary is not behind a local reverse proxy on the same host. Keep `SESSION_DOMAIN` empty unless consoles must share cookies.

Platform **Maintenance** (`/platform/ops`) is an allowlist only: clear cache, restart queues, and a read-only migration status table. There is no free-form command box; deploy-time `migrate` / `db:seed` stay on the server. The **System check** tab runs the readiness probes with their error details and timings, sends one probe job to confirm a worker runs jobs, tests each enabled platform mail server by logging in without sending mail, and checks that `APP_URL` is usable for callbacks; it changes no platform state. The **Servers** tab turns the [server monitor](observability.md#server-monitor-without-prometheus) on and off.

## Observability

Errors, traces, and Prometheus `/metrics` are optional and env-only. Leave them empty until a collector exists; an empty OTLP endpoint records no spans.

| Concern | Config |
|---------|--------|
| Errors / error logs | `plugins/sentry`: `SENTRY_DSN` (empty = off) |
| Traces (OTLP HTTP) | Framework OpenTelemetry: `OTEL_EXPORTER_OTLP_ENDPOINT` or `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` |
| Metrics | `GET /metrics`; protect with `METRICS_TOKEN` in production |

Local Jaeger + Prometheus + Grafana and the full production checklist: [observability.md](observability.md).

Production recipe (Jaeger / Grafana Tempo / any OTLP collector). Keep ~10% of originating traces; unset the sampler only in staging when you need every request:

```ini
OTEL_SERVICE_NAME=laravel-go-admin
OTEL_EXPORTER_OTLP_ENDPOINT=https://otel.example.com:4318
OTEL_TRACES_SAMPLER=parentbased_traceidratio
OTEL_TRACES_SAMPLER_ARG=0.1
METRICS_TOKEN=long-random-secret
```

For Sentry traces, set the full traces URL and auth header instead of the base endpoint (see the framework `tracing.md` Sentry section). Pair with `SENTRY_DSN` when you also want issues; the two pipelines stay separate.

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
- Queued operation-log exports honor the same `from`/`to`/`tz` filters as the sync download.

## Reporting

If you find a vulnerability that affects tenant isolation, auth, or RCE, contact the maintainers privately instead of filing a public issue.
