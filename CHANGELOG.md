# Changelog

## Unreleased

### Added
- Data dictionaries module (CRUD + cached `GET /api/v1/dictionaries/{code}`)
- Login security console (password/lockout policy settings + IP allowlist middleware)
- Async CSV user import task center
- Editable plan entitlements matrix (platform) and tenant “My plan” page
- Social / OIDC sign-in (`GOOGLE_*` / `GITHUB_*` / `MICROSOFT_*` / `OIDC_*`)
- Security audit logs (login/logout/2FA/passkey/impersonation) with 365-day prune, day/event/email filters, and CSV export
- OpenAPI 3 document at `/api/v1/openapi.json` covering mounted `/api/v1` routes
- WebAuthn passkeys (profile register + login)
- `VERSION`, `laravel upgrade:check`, CI migrate/seed smoke, GitHub Release on `v*` tags
- TOTP two-factor authentication with recovery codes (web challenge + API token `otp`)
- Turnstile / hCaptcha provider hooks on login and registration
- Stripe Checkout / Customer Portal and signed webhook plan sync
- Media library module with single-file and chunked uploads
- Billing page for tenant workspaces
- Async operation-log exports (queue + download page)
- SSE unread notification stream and per-event notification preferences
- Operation-log change diffs for role and settings updates
- Dashboard first-run onboarding checklist
- Dedicated `slow` queue for tenant backup/migrate/restore/delete jobs
- Docker Compose full stack (`app`, `queue`, Postgres, Redis)
- `docs/security.md`, `CONTRIBUTING.md`, `UPGRADING.md`

### Changed
- Queued operation-log exports honor `day`/`tz` filters
- Registration page loads CAPTCHA widget when enabled (parity with login)
- README quick start and production checklist
- API docs: settings, media, logs export, security logs, curl examples
