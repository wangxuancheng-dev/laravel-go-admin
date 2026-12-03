# Changelog

## Unreleased

### Added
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
- README quick start and production checklist
- API docs: settings, media, logs export, curl examples
