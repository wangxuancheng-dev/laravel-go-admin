# Tenancy (database per tenant)

Two consoles: **platform** operators manage tenants; **tenant** admins use RBAC and business modules.

With tenancy off (the default) the default database is the only tenant and only the tenant console answers. With tenancy on, the default database becomes the platform database: it holds `tenants`, `tenant_domains`, `tenant_operations`, the queue tables and the platform operators.

Platform operators are the `users` of the platform database. The same user, role and operation-log pages are mounted under `/platform` (a tenant's are under `/admin`) with platform-scoped permissions and roles (`admin`, `viewer`), so operators and tenant users never share a table. Create the first operator with:

```powershell
laravel admin:create --name Ops --email ops@example.com   # asks for the password
```

## Enable

```ini
TENANCY_ENABLED=true
PLATFORM_HOST=admin.example.com
TENANCY_BASE_DOMAIN=example.com
DATABASE_URL=postgres://...   # platform database; or mysql:// / mariadb:// (see README)
TENANCY_STORAGE=              # optional; tenant SQLite files and local backups, default storage/
TENANCY_DB_MAX_CONNECTIONS=5  # connection cap per tenant database
TENANT_SCHEDULE_SHARDS=8      # EnqueueTenantSchedule fan-out pieces (id % N)
TENANT_BACKUP_DISK=s3         # optional; where backups go, default storage/backups
TENANT_BACKUP_DAILY=true      # queue a backup of every ready tenant at 03:00
TENANT_BACKUP_ENCRYPT=true    # optional; encrypt payloads with APP_KEY (.enc)
```

Locally, `PLATFORM_HOST=platform.localhost` and `TENANCY_BASE_DOMAIN=localhost` work without DNS changes: browsers resolve `*.localhost` to 127.0.0.1.

## Login locally

After `laravel migrate` and `laravel db:seed`:

| Console | URL | Accounts |
|---------|-----|----------|
| Platform | http://platform.localhost:8000/login | Seed (first run only): `admin@example.com` / `Admin123`, `demo@example.com` / `Demo1234` (demo is platform `viewer`). Seed skips existing users. Or `laravel admin:create`. |
| Tenant | http://{code}.localhost:8000/login | First admin is created when you provision the tenant in the platform console — not the seed emails above. |

`http://127.0.0.1:8000` and bare `http://localhost:8000` return **404**: the Host is neither `PLATFORM_HOST` nor a known tenant.

A tenant's `/` is its visitors' home page (`resources/js/pages/public/Home.tsx`); staff sign in at `/login` or open `/admin`. The platform's `/` opens its console.

## Request flow (web and api groups)

API routes also run `tenancy.Resolve`. Bearer-protected `/api/v1/*` routes then run `auth.Via` (personal access token) and `authz.LoadUser`. See [api.md](api.md).

1. `tenancy.Resolve` reads the host:
   - `PLATFORM_HOST` → platform scope on the default database;
   - a `tenant_domains.host`, or `{code}.TENANCY_BASE_DOMAIN` → tenant scope on that tenant's database (only when status is `ready`; `pending`/`suspended` answer HTTP 503 with a calm unavailable page, not a debug stack);
   - anything else → 404.

   Lookups cache only the tenant id for a minute under `tenancy:host:{host}` (unknown hosts aren't; the encrypted `DatabaseURL` is never cached), then load the tenant row from the platform database. `tenants.SetStatus`, `Restore` and `Delete` (in `actions/tenants`) clear the tenant's hosts with `tenancy.Forget`; anything else that changes a tenant's status, database URL or domains must call it too. Use a cache store that all processes share (`CACHE_STORE=database` or `redis`) so a change made by a queue worker reaches the web servers at once; with `memory` each process may serve the old host→id mapping for up to a minute.
2. `auth.Session` loads the user from the bound database.
3. `tenancy.GuardSession` logs out a session that signed in on another tenant or console (`tenancy.BindSession` records the console at login), so a cookie shared through `SESSION_DOMAIN` never crosses tenants. A session that still has an auth user id but lost its console binding is logged out unless a remember-me cookie just restored the login (or the request is `ActingAs` in tests).
4. `authz.LoadUser` loads roles and permissions once; `authz.Permission` guards routes.
5. `tenancy.RequireScope` returns 404 for routes of the other console.

## Rules for code

- Tenant data: query with the request or job `ctx`; it is already bound to the tenant database.
- Platform tables from tenant code: `tenancy.Platform(ctx)`.
- The cache and rate limiter are shared by every tenant. File disks default to shared `FILES_DISK` / `PUBLIC_FILES_DISK`, unless the tenant has platform-configured `storage_config` (then `tenancy.PrivateDisk` / `PublicDisk` open that S3 bucket). Scope what tenant code writes:
  - cache: `tenancy.Cache(ctx).Put(ctx, "plan", v, ttl)` instead of `cache.Put`;
  - rate limits and other raw keys: `tenancy.Key(ctx, "login:"+email)`;
  - files: `tenancy.PublicDisk(ctx).Put(ctx, tenancy.FilePath(ctx, "avatars/1.png"), b)` writes `tenants/{id}/avatars/1.png`.
- Background goroutines started from a request must keep the bound context (`context.WithoutCancel(ctx)`).

### Guarding against unscoped shared stores

`go test ./tests/lint` (also in CI and optional `.githooks/pre-commit`) scans every package and fails when code:

- imports `go.laravel.com/cache` (allowed only in `internal/tenancy` and cache migrations);
- passes `rate.Check` / `Hit` / `Clear` / `Attempt` a key that isn't `tenancy.Key(…)` or a variable assigned from it in the same function;
- passes a `storage` function or disk method a path that isn't `tenancy.FilePath(…)` or a variable assigned from it (`actions/tenants` stores backups under `tenants/{code}` itself; mark a path every tenant shares with `// tenancy:shared`);
- registers a queued job that does not embed `tenancy.Job`, `tenancy.PlatformJob`, or `tenancy.ConsoleJob`;
- calls `queue.Dispatch` outside `internal/tenancy` (use `tenancy.Dispatch` so unique jobs can stamp the tenant code).

The check reads syntax, not types: it can't follow a key built in another function, so build scoped keys next to the call.

Enable the git hook once: `git config core.hooksPath .githooks`.

## Queued jobs

Every job declares which database it works on by embedding one of:

```go
type SendInvoice struct {
    tenancy.Job          // tenant data
    InvoiceID int64
}

type RunTenantOperation struct {
    tenancy.PlatformJob  // platform data
    OperationID int64
}

type ImportUsers struct {
    tenancy.ConsoleJob   // whichever console dispatched it
    ImportID int64
}
```

`tenancy.Enter` puts the tenant id in the context as a hidden log value, and the queue carries hidden values into the job. On the worker, `tenancy.BindTenant` / `BindConsole` reads it back and binds the job:

| Situation | `Job` | `ConsoleJob` | `PlatformJob` |
|-----------|-------|--------------|---------------|
| Tenancy off | Default DB | Default DB | Platform DB |
| Tenant id present | That tenant | That tenant | Platform DB |
| No tenant id (platform console / unbound command) | Fails with `tenancy.ErrNoTenant` | Platform DB | Platform DB |
| Tenant deleted | Job deleted | Job deleted | — |
| Tenant pending or suspended | Released 5 minutes | Released 5 minutes | — |

Scheduled tasks and commands are unbound: loop with `tenancy.EachTenant(ctx, fn)` (or `EachTenantShard` for a slice of ready tenants) to dispatch per tenant (see `commands/schedule.go`). The queue tables live in the platform database, so one `laravel queue:work` serves every tenant.

Dispatch jobs with `tenancy.Dispatch`, not `queue.Dispatch`. Unique locks live on the shared default cache and are not tenant-scoped by the framework, so `tenancy.Dispatch` stamps the bound tenant code (or `platform` / `default`) onto `Job` / `ConsoleJob`, and a unique job's `UniqueID` includes that code with `tenancy.UniqueKey`. Set `UniqueFor` rather than unbounded `Unique`, so a lost or cleared job cannot hold the lock indefinitely.

### Per-tenant timed work (`Module.TenantSchedules`)

For work that must run on every ready tenant on a cadence you choose (tens of seconds, every minute, every few minutes, …), register `Module.TenantSchedules` instead of writing your own full `EachTenant` cron:

```go
TenantSchedules: []module.TenantSchedule{{
    Name: "acme.sync", Expression: "Every thirty seconds", Description: "Pull remote state.",
    Every: (*schedule.Task).EveryThirtySeconds,
    Run:   syncOnce,           // ctx is already bound to that tenant
    Queue: "fast",             // or "tenant" for minute-plus runs
    // SkipIfBusy: module.Bool(false), // allow overlap (e.g. 30s trigger / 70s run)
}},
```

`commands.Tasks` expands each entry into a platform schedule item that only calls `jobs.EnqueueTenantSchedule`. That pushes `TENANT_SCHEDULE_SHARDS` (default 8) lightweight `DispatchTenantScheduleShard` jobs on `fast`; each shard dispatches one `RunTenantSchedule` per ready tenant onto the queue from `Queue` (`fast` by default, use `tenant` for long work so short jobs are not blocked; backups stay on `slow`).

- **SkipIfBusy** (default true): if the same tenant+name is still running, the beat is skipped. Set `module.Bool(false)` to overlap in the background.
- **Timeout / LockTTL**: default 1m on `fast`, 3m on `tenant`; lock TTL follows Timeout when skipping busy runs.
- Scale out by raising `TENANT_SCHEDULE_SHARDS` and adding `queue:work` replicas (optionally one fleet for `fast`, one for `tenant`, one for `slow`). Toward tens of thousands of tenants, prefer larger shard counts and more workers before changing registration APIs.

| Scale (ballpark) | `TENANT_SCHEDULE_SHARDS` | `queue:work` |
|------------------|--------------------------|--------------|
| Dozens of tenants, light schedules | `8` (default) | One process `--queue=fast,tenant,slow,default --concurrency=4`–`8` is enough |
| Hundreds of tenants or denser beats | `16`–`32` | Split `fast` / `tenant` / `slow`; raise concurrency or replicas from backlog |
| Thousands–tens of thousands | `32`–`64`+ | Prefer more shards and machines; `concurrency` is a global pool, not one slot per tenant |

Change `TENANT_SCHEDULE_SHARDS` in `.env` only, then restart the scheduler and workers that listen on `fast`. Extra empty queue names in the listen list are nearly free. Deployments with bank collection (e.g. hook-saas) add `collect` / `payouts` and a cards×duration formula — see that repo’s tenancy docs.

Do not put backup/migrate work on these schedules — keep using `RunTenantOperation` on `slow`.

**Later (not built yet): platform-configured intervals per tenant.** Keep using this fan-out and the `fast` / `tenant` queues. When a business needs it, store interval/enabled on the platform (per tenant + task name), and have each run finish by dispatching the next attempt with `Delay` / `DelayUntil` read from that row so a change (10s → 30s) applies on the following beat for that tenant only. A coarse `TenantSchedules` or one-shot enqueue can re-seed in-flight chains after deploy. Do not expect changing `Every` in Go to hot-reload — that stays compile-time; dynamic cadence belongs in the job + platform config.

`bootstrap` refuses to start if a job in `jobs.All` embeds none of those types, or overrides `Middleware()` without listing `BindTenant` / `BindPlatform` / `BindConsole` first; an unbound job would silently touch whichever database the worker started with. Duplicate `TenantSchedule` names also refuse to boot.

## Lifecycle (platform console)

| Step | What happens |
|------|--------------|
| Create (`POST /platform/tenants`) | Validates code (slug, unique), domains and DB URL; stores the URL encrypted with `APP_KEY`; creates the database (default `storage/tenants/{code}.sqlite`), runs `migrations.Tenant()`, syncs permissions and creates the first administrator from the form. On failure the tenant row is removed; the form shows a generic message and the cause goes to the server log. |
| Suspend / resume (`POST` / `DELETE …/{tenant}/suspension`) | `ready` ⇄ `suspended`. |
| Operations (`POST …/{tenant}/operations`, `kind=…`) | Queued as `RunTenantOperation`, recorded in `tenant_operations` and shown on the tenant page. One operation per tenant at a time (a lost one frees the tenant after an hour). |
| Retry (`POST /platform/operations/{operation}/retry`) | Queues a failed operation again with the same kind (and, for a restore, the same backup), under the same rules. `/platform/operations` lists every tenant's operations, filterable by tenant code, kind and status. A failure publishes `events.TenantOperationFailed`, which notifies every operator with `platform.tenants.manage` (`tenant_operation.failed`, a platform-only notification preference). |
| Change database (`PUT …/{tenant}/database`) | Suspended tenants only, with no operation running. Opens the new URL on a connection of its own and requires a `users` table there (a missing SQLite file is refused, not created), then stores the URL, closes the old pool and forgets the cached hosts. Nothing is copied: restore or replicate the data first. A previous SQLite file under `storage/tenants` is removed by the daily orphan cleanup. |
| Change storage (`PUT …/{tenant}/storage`) | Suspended tenants only, with no operation running. Probes the S3-compatible bucket (MinIO / R2 / AWS), then stores encrypted settings in `tenants.storage_config`. Both private and public file ops for that tenant use that disk; paths stay `tenants/{id}/…`. Empty / `DELETE …/storage` returns the tenant to shared `FILES_DISK` / `PUBLIC_FILES_DISK`. Saving does not copy objects — run `migrate_storage`. |
| Probe storage (`POST …/{tenant}/storage/probe`) | Same fields as change storage; checks put/get/delete without saving. |
| Plan (`PUT …/{tenant}/plan`) | `plan`, plus optional `trial_ends_at` / `plan_expires_at` as `YYYY-MM-DD` in `tz` (lasting through that day) or RFC 3339. An omitted date is cleared. |
| Plans (`/platform/plans`) | Plans are rows in `plans` on the platform database: a slug (fixed once created), a name, the Stripe price a subscription bills at, whether tenants may buy it at checkout, and the display order. A new plan copies the features and limits of the plan it is based on, and keeps that plan's tier for features and limits modules add later. A plan with tenants on it can't be deleted, nor can `free`, the plan every lapsed or unknown plan falls back to. The Stripe webhook maps a subscription's price back to its plan. |
| Plan deadline | A paid plan drops to free at `plan_expires_at` or, with none set, at `trial_ends_at`. The tenant list filters by `ending=7`, `30` or `expired`, and the dashboard counts plans ending within 7 days. Billing's daily task (`remind-ending-plans`, 09:00 UTC, `Module.Schedule`) sends a `plan.ending` notification 7 days and 1 day ahead: to every operator with `platform.tenants.manage`, and inside each ready tenant to users with `billing.manage`. |
| Usage ranking | API calls are metered per tenant in its scoped cache (`metering`), so an hourly scheduled task (`roll-up-tenant-usage`) copies each ready tenant's last 14 days into `tenant_usage` on the platform database, keeping 90 days. The platform dashboard ranks the top 10 tenants over the last 7 days from there. |
| Probe (`POST …/{tenant}/probe`) | Opens the tenant's database on a connection of its own and checks for the tenant schema, without touching the shared pool or the tenant's status. Useful before resuming a pending or suspended tenant. |
| Export (`GET /platform/tenants/export`) | The tenant list as CSV with the list's filters (`q`, `status`, `plan`, `tag`, `ending`), read in batches of 500. Formula-like cells are quoted. |
| Profile (`PUT …/{tenant}`) | Name, custom domains, internal `notes` and up to 10 `tags` (`tenant_tags`). The tenant list searches notes and filters by `tag`. |

| Operation | Requires | Does |
|-----------|----------|------|
| `migrate` | — | Pending migrations + new module permissions; stores a `schema_version` fingerprint on success. The tenant list derives schema status (`current` / `pending` / `migrating` / `failed`) from that fingerprint and the latest migrate operation. `laravel tenants:migrate` does the same for every tenant after a deploy, recording an operation per tenant so it never overlaps a backup or restore; a busy tenant fails the command. `--queue` hands them to the workers to run in parallel. |
| `backup` | — | SQLite: `VACUUM INTO`; Postgres: `pg_dump`; MySQL/MariaDB: `mysqldump --single-transaction`. Made in a temp directory, then streamed to `tenants/{code}/{time}.sqlite|.sql|.mysql.sql` on the backup disk; with `TENANT_BACKUP_ENCRYPT=true` the payload is encrypted with `APP_KEY` and stored as `.enc`. Older backups beyond the tenant's plan limit (*Backups kept* in Entitlements) are deleted. Every ready tenant is backed up whatever its plan; the `backups` feature only lets the tenant see and download them, and exists only with `TENANT_BACKUP_DAILY=true` (otherwise it is off on every plan and greyed out in Entitlements). |
| `restore` | suspended | Decrypts `.enc` when needed. SQLite: copies the backup to a new file and points the tenant at it, so no process reads a file swapped under it; the old file is removed by the daily orphan cleanup a day later. Postgres: drops the database's tables, including any a newer version added, and replays the dump with `psql`, in one transaction. MySQL/MariaDB: does the same with `mysql`; MySQL commits each table change, so a restore that fails midway leaves only the tables it reached: fix the cause and restore again. |
| `delete` | suspended | Takes a final backup, removes the tenant and its domains, deletes a SQLite file. A Postgres or MySQL database is left for you to drop. |
| `migrate_storage` | suspended | Copies `tenants/{id}/` from the shared private and public disks onto the tenant's configured bucket (same relative paths). Requires `storage_config` already saved. |

Postgres backup and restore need `pg_dump` / `psql` of a matching major version on the worker's `PATH`; MySQL and MariaDB need `mysqldump` / `mysql` (the password goes through a temporary option file, never the command line). Tenant database URLs may be `sqlite:`, `postgres://`, `mysql://` or `mariadb://`, and so may `DATABASE_URL`. Create a MySQL or MariaDB tenant database first, with `utf8mb4` and a case-insensitive collation (`utf8mb4_0900_ai_ci`; on MariaDB 10.10+ `utf8mb4_uca1400_ai_ci`, older MariaDB `utf8mb4_unicode_520_ci`), since tables take the database's defaults and searches rely on the collation to ignore case. Avoid `utf8mb4_unicode_ci`, which treats different emoji and rare CJK characters as equal; use `utf8mb4_0900_as_ci` where accents change meaning (see README). The database user needs the usual table rights. Backups take one consistent snapshot (`--single-transaction`) rather than table locks, so `mysqldump` needs only `SELECT` (plus `SHOW VIEW` and `TRIGGER` if you add views or triggers), and `--no-tablespaces` spares it the `PROCESS` privilege.

### Per-tenant file storage (S3 / MinIO)

By default every tenant shares `FILES_DISK` / `PUBLIC_FILES_DISK` with path isolation. For bucket isolation, suspend the tenant and set storage on the platform tenant page:

- **Endpoint** — required for MinIO / R2 (e.g. `http://minio:9000`); leave empty for Amazon S3.
- **Path-style** — enable for MinIO (`AWS_USE_PATH_STYLE_ENDPOINT` equivalent).
- **Bucket / keys / region** — tenant-owned credentials, encrypted with `APP_KEY` like `database_url`.
- **Public URL** — optional CDN or public base for `Disk.URL`; otherwise `PublicURL` falls back to temporary (presigned) URLs.

After save, queue **Migrate storage** so existing objects under `tenants/{id}/` are **copied** onto the new disk (shared-disk originals are left in place). Article bodies store `media:{id}` refs, so URLs resolve against whatever disk the tenant uses after the copy.

### Backups on S3 / R2

Backups use Laravel's filesystem disks, so any S3-compatible store works. Setting `AWS_BUCKET` adds the `s3` disk:

```ini
TENANT_BACKUP_DISK=s3
AWS_BUCKET=acme-backups
AWS_ACCESS_KEY_ID=...
AWS_SECRET_ACCESS_KEY=...
AWS_DEFAULT_REGION=auto                                   # R2
AWS_ENDPOINT=https://<account>.r2.cloudflarestorage.com   # R2 / MinIO
```

For a bucket of its own, add a `config.S3Disk` in `bootstrap.Options().Configure` and name it in `TENANT_BACKUP_DISK`. Keep the bucket private: backups hold every tenant's data. Retention runs after each backup of that tenant, so a deleted tenant's backups (including its final one) stay until you remove them; use a bucket lifecycle rule to expire them.

## Production notes

- Laravel's `middleware.TrustHosts` only answers `APP_URL` and its subdomains. With tenancy on, `bootstrap` swaps it for `tenancy.TrustHosts`, because `tenancy.Resolve` already answers 404 for any host that isn't the platform host, a tenant subdomain or a registered tenant domain. With tenancy off, the framework's check stays.
- Run the HTTP server, queue workers, and scheduler as **separate processes** (Compose already splits `app` and `queue`). With `QUEUE_CONNECTION=sync`, jobs run inside the request and you don't need a worker.
- Scale web and workers across machines freely: share `QUEUE_CONNECTION` (`redis` or `database`) and listen with `laravel queue:work --queue=fast,tenant,slow,default` (optional `--concurrency=N`). Prefer separate fleets for `fast` / `tenant` / `slow` when tenant schedules are heavy. One worker fleet can still serve every tenant; after deploy run `laravel queue:restart`.
- The scheduler may run on every host: each task in `commands/schedule.go` is marked `OnOneRunner()`, so it still runs once (add `WithoutOverlapping` for long runs). Most entries only dispatch jobs, so heavy work still lands on the workers.
- On more than one machine, everything shared must live off the machine:
  - `CACHE_STORE=database` or `redis`, never `memory`: tenant lookups, password reset tokens, impersonation links, rate limits, API quotas, unique job locks and the scheduler's `OnOneRunner` locks all live in the cache.
  - `SESSION_DRIVER=database` or `redis`.
  - `FILES_DISK` (imports, exports, upload chunks) and `PUBLIC_FILES_DISK` (avatars, media) name a shared disk such as `s3`. They default to the framework's `local` and `public` disks, which are directories on one machine: a worker couldn't read an import a web server received, and other web servers would 404 on uploaded media. Tenants with their own `storage_config` use that S3 bucket instead; tenants without one still need the shared disks.
  - `TENANT_BACKUP_DISK` names a shared disk too, or each machine keeps its own backups.
  - Plans, the plan feature matrix and plan limits are read from the platform database and cached in each process for 30 seconds, so an edit reaches every server within that time.
- Each process keeps a connection pool per tenant it served. Idle connections close after a minute and a pool unused for an hour is closed, so open connections follow active tenants, at most `TENANCY_DB_MAX_CONNECTIONS` each. Size Postgres or MySQL `max_connections` for (active tenants × that cap × processes).
- SQLite tenants only suit a single server; use Postgres or MySQL once the app runs on several. A daily task deletes SQLite files no tenant points at any more (older than a day), such as one a restore replaced while another process held it.
- Keep `SESSION_DOMAIN` empty unless consoles must share cookies; `GuardSession` protects you either way.
- Behind a TLS-terminating proxy, set `TRUSTED_PROXIES` to that proxy's CIDR (see `.env.example`); otherwise IP allowlists, rate limits, and Secure cookies see the proxy address, not the visitor.
- Rotating `APP_KEY` makes stored tenant URLs and `storage_config` undecryptable; re-encrypt them first.
- Point `TENANT_BACKUP_DISK` at object storage in production; backups on the server's disk don't survive losing it.

## One domain for staff, another for visitors

Set domains aside when a CDN should let only known IPs reach the console:

| Domain | Serves | At the CDN |
|--------|--------|------------|
| `PLATFORM_HOST` (comma-separated for several) | platform console | allowlist |
| tenant domain, *Console only* | `/admin`, `/login` and the rest of sign-in, `/api/v1`; `/` opens the console | allowlist |
| tenant domain, *Visitors only* | home page, `/members`, `/pay`, `/support`, `/api/public/v1`… | open |
| `{code}.TENANCY_BASE_DOMAIN` | whatever no domain is set aside for: once a tenant has both kinds, nothing | |

- A tenant needs a domain of its own for this; one is enough. Set `www.a.com` to *Visitors only* and the `{code}` subdomain keeps only the console, or set `admin.a.com` to *Console only* and it keeps only visitors' pages. In the first case allowlist that one subdomain at the CDN, not the wildcard, which other tenants' visitors use.
- Tenants add domains themselves on plans with `custom_domains`, and every domain counts towards the plan's limit. Platform operators can add them, and choose what they serve, for any tenant.
- The wrong host answers 404. Payment callbacks (`Module.OpenWeb`) answer on every host.
- Leave `/payments/` and `/stripe/webhook` open at the CDN on `PLATFORM_HOST`: subscription payments are confirmed there. Tenants reach the platform's `/support` there too.
- Third-party sign-in returns to the domain it started on: register `/auth/{provider}/callback` for each console domain, and `/members/auth/{provider}/callback` for each visitors' domain.
- `/api/v1` goes with the console, so outside integrations need their IPs on the allowlist too, or a domain left on *Console and visitors*.
- A domain can be set to *Console only* only from a console opened on a host that will still serve it, so nobody locks themselves out. Platform operators can always change it back.
- Invites, impersonation links and notices go to the console domain; share links, the support widget and mail to visitors go to the visitors' domain (the primary one, or else the oldest).
- With tenancy off, name the hosts in `CONSOLE_HOSTS` and `PUBLIC_HOSTS` instead.
- Passkeys belong to the host they were added on.
- Let the origin accept only the CDN's IPs, or the allowlist can be bypassed, and set `TRUSTED_PROXIES` to the CDN's ranges.
- Let the CDN follow the origin's `Cache-Control`, and never force it to cache pages. Built assets (`/build/assets/`) are cached for a year under hashed names; everything else that sets no header of its own answers `private, no-cache` (`middleware/cache.go`), so a release needs no purge.

In code, `tenancy.RequirePurpose` guards the route groups, `tenancy.ConsoleURL` links to the console, `tenancy.HostURL` to visitors' pages, and `tenancy.VisitorURL` does the same for a link made in a request.

## Custom domains & automatic HTTPS

Tenants on plans with the `custom_domains` feature enabled (default: `pro` and `enterprise`, capped by the `custom_domains` plan limit) can attach custom domains at `/admin/domains` (requires `domains.manage`).

1. **Ownership verification**:
   - Self-service domains start in `pending` state with a random `verification_token` (`verify=<hex>`). Unverified domains are rejected by host routing (`404`).
   - Verification passes when DNS has either:
     - a **TXT** record on `_verify.<host>` (or `<host>`) matching `verification_token`, or
     - a **CNAME** record on `<host>` pointing to `<code>.<TENANCY_BASE_DOMAIN>`.
   - Tenants or platform operators can trigger verification on demand, and the scheduled task `verify-pending-domains` polls pending domains every five minutes.
   - Domains added directly by platform operators in the platform console are marked `verified` immediately.

2. **What a domain serves**: each verified domain serves the console and visitors, the console only, or visitors only. Choose it at `/admin/domains` or on the platform's tenant page; any number of domains may share a purpose. See [One domain for staff, another for visitors](#one-domain-for-staff-another-for-visitors).

3. **Reverse-proxy On-Demand TLS (`GET /internal/tls/ask?domain=<host>`)**:
   - Returns `200` only for the platform host, a `ready` tenant's base subdomain, or a `verified` custom domain belonging to a `ready` tenant; returns `404` otherwise.
   - **Never expose `/internal/tls/ask` to the public internet** — only allow the reverse proxy on localhost or a private network to reach it.

Example `Caddyfile` using Caddy On-Demand TLS:

```nginx
# Caddyfile (Caddy On-Demand TLS)
{
    on_demand_tls {
        ask http://127.0.0.1:8080/internal/tls/ask
    }
}

https:// {
    tls {
        on_demand
    }

    @internal path /internal/*
    respond @internal 404

    reverse_proxy 127.0.0.1:8080
}
```

Set `TRUSTED_PROXIES=127.0.0.1/32` (or Caddy's private CIDR) so `X-Forwarded-For` and `X-Forwarded-Proto` are trusted.