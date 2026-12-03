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

## Next

- Encrypting backups at rest (beyond the bucket's own encryption)
- Tenant plans / feature flags per tenant
- Per-tenant rate limits and usage metering
- Impersonating a tenant admin from the platform console (audited)