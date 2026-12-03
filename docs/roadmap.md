# Roadmap

## Done

- RBAC tenant console: users, roles, operation logs, server-filtered menus
- Declarative in-process modules (`internal/module`), self-contained samples (articles, tasks, settings, media, billing)
- Dual console + database-per-tenant lifecycle, backups, tenant-aware queues
- API tokens/clients, scopes, quotas, webhooks, metering, notifications
- Settings, CSV + async exports, Docker Compose, docs/CONTRIBUTING
- TOTP 2FA, CAPTCHA hooks, Stripe checkout/portal/webhooks
- Security audit logs (login/logout/2FA/passkey/impersonation, 365-day retention)
- OpenAPI 3 at `GET /api/v1/openapi.json` (`docs/openapi.yaml`)
- WebAuthn / passkeys (register on profile, sign-in on login)
- Release quality: `VERSION`, `upgrade:check`, CI migrate+seed smoke, tag release workflow

## Next

- Stronger CAPTCHA UX (invisible widgets)
- Richer Stripe catalog (add-ons, invoices UI, tax)
- Discoverable passkeys (conditional UI / autofill)

## Later

- SSO / OIDC for platform and tenant consoles
- Optional Reverb fan-out beyond SSE
- Generated SDKs from OpenAPI
