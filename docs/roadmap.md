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
- Stateless `/api/v1` personal access tokens (issue / list / revoke / expiry); `/me`, users, articles, operation logs
- Forgot / reset password (web + `/api/v1`)
- Tenant plans + feature flags (`free` / `pro` / `enterprise`); platform plan editor
- Optional app-level backup encryption (`TENANT_BACKUP_ENCRYPT`, `.enc` via `APP_KEY`)
- Platform impersonation: short-lived tenant API token (pro+)
- API client keys sketch (`api_clients`); security headers; day+timezone operation-log filters; metering sketch

## Next

- Platform UI (and/or command) to update a tenant's encrypted `database_url`: rotate DB password or point at a new database after a connectivity check; clear host cache (`tenancy.Forget`) on success
- Per-tenant object storage (S3/R2/MinIO credentials or disk config), so uploads and backups can use a tenant's own bucket instead of only shared disks + `tenancy.FilePath` prefixes
- Optional token / client scopes beyond role permissions
- CAPTCHA or step-up on public auth endpoints
- CSP / HSTS tuned for production hosts
- Admin UI for listing personal access tokens and API clients
- Usage dashboards on top of metering counters
