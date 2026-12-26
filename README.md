# Laravel Go Admin

[![CI](https://github.com/wangxuancheng-dev/laravel-go-admin/actions/workflows/ci.yml/badge.svg)](https://github.com/wangxuancheng-dev/laravel-go-admin/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.27.5+-00ADD8?logo=go&logoColor=white)](https://go.dev/dl/)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE.md)
[![Version](https://img.shields.io/badge/version-0.2.0-blue.svg)](CHANGELOG.md)

Production-minded **admin starter** for [Laravel Go](https://laravel.com/go/) — Inertia, React, TypeScript, Tailwind, and shadcn-style UI. Use it as a single console by default; turn on tenancy when you need SaaS.

**Core** RBAC admin · **Modules** as in-process plugins · **Optional tenancy** with DB-per-tenant dual consoles.

## Screenshots

<p align="center">
  <img src="docs/screenshots/login.png" alt="Login" width="48%" />
  &nbsp;
  <img src="docs/screenshots/console.png" alt="Platform console" width="48%" />
</p>
<p align="center"><sub>Login · Platform dashboard</sub></p>

<p align="center">
  <img src="docs/screenshots/tenants.png" alt="Tenants" width="48%" />
  &nbsp;
  <img src="docs/screenshots/users.png" alt="Users" width="48%" />
</p>
<p align="center"><sub>Tenant lifecycle · Users &amp; roles</sub></p>

<p align="center">
  <img src="docs/screenshots/tenant.png" alt="Tenant console" width="48%" />
  &nbsp;
  <img src="docs/screenshots/support.png" alt="Support chat" width="48%" />
</p>
<p align="center"><sub>Tenant console · Support chat</sub></p>

## Quick start

Requires Go **1.27.5+** (or `GOTOOLCHAIN=go1.27.5`), Node.js 20+, and the [Laravel CLI](https://laravel.com/go/docs).

```powershell
$env:GOTOOLCHAIN = "go1.27.5"
$env:Path = "$env:USERPROFILE\.laravel\bin;$env:Path"
copy .env.example .env   # first clone only; keep APP_KEY stable

laravel migrate
laravel db:seed
npm install
laravel dev
```

Open http://127.0.0.1:8000/login.

| Email | Password | Role |
|-------|----------|------|
| `admin@example.com` | `Admin123` | Administrator |
| `demo@example.com` | `Demo1234` | Editor (tenancy off) / platform viewer (tenancy on) |

Seed writes these users only if missing — re-running seed never resets passwords. If a local password drifted, use `laravel admin:create` or change it in the UI.

| Mode | URL | Notes |
|------|-----|-------|
| Tenancy **off** (default) | http://127.0.0.1:8000/login | Single console |
| Tenancy **on** | http://platform.localhost:8000/login | `127.0.0.1` / bare `localhost` → **404**. Tenant apps: `http://{code}.localhost:8000/login` |

With tenancy on, the seeded DB is the **platform**; each new tenant gets its first admin from the create form (not the emails above).

### Tenancy on (local)

```ini
TENANCY_ENABLED=true
PLATFORM_HOST=platform.localhost
TENANCY_BASE_DOMAIN=localhost
```

Migrate, seed, then `laravel dev`. Details: [docs/tenancy.md](docs/tenancy.md).

### Durable workflow sample

Needs a worker that can delay jobs (`QUEUE_CONNECTION=database` / `redis` / `sqs`):

```powershell
laravel queue:work
# other terminal
laravel workflow:demo
laravel workflow:show <run-id>
```

`demo.ping` logs, sleeps (default 5s), then logs again. Framework docs: [Workflows](https://laravel.com/go/docs).

Realtime (optional): CSV export/import progress can refresh Exports/Imports via Reverb when configured; default `BROADCAST_CONNECTION=log` keeps polling only. See [docs/realtime.md](docs/realtime.md).

### Production checklist

Full guide (build, processes, proxy, checklist): [docs/deploy.md](docs/deploy.md).

- [ ] `APP_ENV=production`, `APP_DEBUG=false`
- [ ] HTTPS `APP_URL`, strong `APP_KEY`
- [ ] Shared cache (`CACHE_STORE=database` or `redis`)
- [ ] `PASSWORD_BREACH_CHECK=hibp`
- [ ] Ship binary + `.env` + `public/` (Vite `build/`) + writable `storage/`
- [ ] `SERVER_HOST=0.0.0.0` when needed; `TRUSTED_PROXIES` behind nginx/ALB
- [ ] Separate processes: web, `queue:work`, and cron `schedule:run` (or long-lived `schedule:work` in containers)
- [ ] `migrate --force` on cutover; `queue:restart` after replacing the binary
- [ ] Optional: `SENTRY_DSN` for errors; `OTEL_*` for traces + `METRICS_TOKEN` (sample traces in production — see [observability](docs/observability.md))

Production turns on HSTS + CSP via `SecurityHeaders`. Webhooks are SSRF-checked; API traffic is plan-quota limited. See [docs/security.md](docs/security.md) and [tenancy production notes](docs/tenancy.md#production-notes).

## Stack

| Layer | Choice |
|-------|--------|
| Backend | Laravel Go (`go.laravel.com`) |
| Frontend | Inertia + React + TypeScript + Tailwind |
| UI | shadcn-style components (in-repo) |
| Tables | TanStack Table v8 |
| Auth | Session login + permission middleware |
| Modules | Declarative registry (`internal/module`, `modules/*`) |
| Tenancy | Optional DB-per-tenant (platform + tenant consoles) |
| DB (default) | **SQLite** (`storage/database.sqlite`) |
| DB (production) | Postgres, or MySQL 8.0+ / MariaDB, for the platform and each tenant |
| Optional | Docker Compose Postgres (+ sample tenant DBs) + Redis |

## Features

### Core

- RBAC via `authz.Permission`; roles/permissions loaded once per request; server-filtered menus
- Users / roles CRUD; admin role and own account protected
- Operation logs with day/timezone filters and CSV export
- zh / en UI, confirm dialogs, mobile navigation
- Forgot/reset password, email verification, TOTP 2FA, WebAuthn / passkeys, social / OIDC
- Profile / avatar / sessions, notifications bell, impersonation banner

### Modules

- In-process plugins: permissions, menus, migrations, and routes per console
- Samples: articles, tasks, settings, media, billing, dictionaries
- Workspace Settings (site name, support email, timezone) — web + `/api/v1`
- `laravel make:module` scaffold from a field list (list, form, CSV, API, translations, test); plan feature gates hide menus and block routes

### Tenancy

- Dual console (platform + tenant); optional DB-per-tenant lifecycle
- Create / suspend / resume; queued migrate, backup, restore, delete with history
- Platform operators (`admin` / `viewer`, `laravel admin:create`); tenant-aware jobs checked at boot
- Session never crosses tenants or consoles
- Scope guard in CI (`go test ./tests/lint`): no unscoped `cache` / `storage`; rate keys via `tenancy.Key`

### API & ops

- `/api/v1` tokens, client keys + scopes, quotas, webhooks (HMAC + delivery log/retry)
- Tenant plans / entitlements, optional backup encryption, Stripe checkout / portal
- Durable workflow sample: `laravel workflow:demo` (needs `queue:work`)
- Feature tests + Vitest; Docker Compose; OpenAPI at `/api/v1/openapi.json`

## Docs

Browse as a site (VitePress, English / 简体中文): first time `cd docs; npm install`, then from the repo root `npm run docs:dev` (start with [getting-started](docs/getting-started.md) or [zh/getting-started](docs/zh/getting-started.md)). After the first push to `main`, GitHub Pages deploys from [`.github/workflows/docs.yml`](.github/workflows/docs.yml) — enable **Settings → Pages → Source: GitHub Actions**.

| Topic | Link |
|-------|------|
| Getting started | [docs/getting-started.md](docs/getting-started.md) |
| Modules | [docs/modules.md](docs/modules.md) |
| Plugins | [docs/plugins.md](docs/plugins.md) · [catalog](docs/plugins-catalog.md) |
| Tenancy | [docs/tenancy.md](docs/tenancy.md) |
| Time and timezone | [docs/timezone.md](docs/timezone.md) |
| HTTP API | [docs/api.md](docs/api.md) · [OpenAPI](handlers/openapi/openapi.yaml) |
| Deploy | [docs/deploy.md](docs/deploy.md) |
| Security | [docs/security.md](docs/security.md) |
| Layout | [docs/directory-layout.md](docs/directory-layout.md) |
| AG Grid (optional) | [docs/ag-grid.md](docs/ag-grid.md) — per-page complex grids; default lists stay on `DataTable` |
| Observability | [docs/observability.md](docs/observability.md) (local Jaeger/Prometheus/Grafana + production) |
| Roadmap | [docs/roadmap.md](docs/roadmap.md) |
| Upgrade, and products built on this app | [UPGRADING.md](UPGRADING.md) |
| Changelog | [CHANGELOG.md](CHANGELOG.md) |
| Contributing | [CONTRIBUTING.md](CONTRIBUTING.md) |
| Framework | [laravel.com/go/docs](https://laravel.com/go/docs) |

Add a module under `modules/` that exports `module.Module`, then register it in `bootstrap/app.go`. Tenancy scope check: `go test ./tests/lint` or `pwsh ./scripts/check-tenancy-scope.ps1`.

## Docker

```powershell
docker compose up --build
```

Runs `app` + `queue` (`fast,tenant,slow,default`) + Postgres + Redis. Copy `.env.example` → `.env`, set `APP_KEY`, then migrate/seed against the Compose Postgres URL.

### Observability (Jaeger + Prometheus + Grafana)

```powershell
docker compose -f docker-compose.observability.yml up -d
```

Then set `OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318` on the app. UIs: Jaeger `:16686`, Grafana `:3000` (`admin`/`admin`), Prometheus `:9090`. Full local and production guide: [docs/observability.md](docs/observability.md).

### Postgres only

```powershell
docker compose up -d postgres
# DATABASE_URL=postgres://postgres:postgres@127.0.0.1:5432/laravel_go_admin
laravel migrate
laravel db:seed
```

Init also creates `tenant_acme` and `tenant_beta` for provision demos.

### MySQL or MariaDB

Create the database with `utf8mb4` and a case-insensitive collation: tables take the database's defaults, and searches rely on the collation to ignore case.

```sql
CREATE DATABASE laravel_go_admin CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
-- MariaDB 10.10+: utf8mb4_uca1400_ai_ci; older MariaDB: utf8mb4_unicode_520_ci
```

Avoid `utf8mb4_unicode_ci`: its old Unicode 4.0 rules treat every character outside the basic plane as equal, so different emoji or rare CJK characters (common in names) collide in unique names and match each other in searches. The `ai` collations also ignore accents, so `cafe` finds `Café` but `Café` and `Cafe` count as the same name; where accents change meaning, as in Vietnamese, use `utf8mb4_0900_as_ci` (accent-sensitive, still case-insensitive) instead.

```ini
DATABASE_URL=mysql://app:secret@127.0.0.1:3306/laravel_go_admin
# MariaDB: mariadb://… so the query builder writes SQL MariaDB accepts
# TLS or timeouts go in the query string, e.g. ?tls=true&timeout=5s
# Percent-encode special characters in the password: p@ss → p%40ss
```

Then `laravel migrate` and `laravel db:seed` as above. Tenant databases take the same URLs (create each database the same way first). Tenant backups need `mysqldump` and `mysql` on the worker's `PATH`; see [docs/tenancy.md](docs/tenancy.md). Tested on MySQL 8.0 (CI) and 8.4; MariaDB is supported through the same driver but not covered by CI.

## License

MIT — see [LICENSE.md](LICENSE.md).

---

## 中文

开源管理后台底座：RBAC、进程内声明式模块；默认单控制台，需要时再打开双控制台（平台 + 租户）与每租户独立数据库。本地默认 SQLite、单库。

```powershell
laravel migrate
laravel db:seed
laravel dev
```

| 邮箱 | 密码 |
|------|------|
| `admin@example.com` | `Admin123` |
| `demo@example.com` | `Demo1234` |

- 默认：http://127.0.0.1:8000/login
- 多租户：http://platform.localhost:8000/login（`127.0.0.1` → **404**）。`.env`：`TENANCY_ENABLED=true`、`PLATFORM_HOST=platform.localhost`、`TENANCY_BASE_DOMAIN=localhost`
- 密码对不上：`laravel admin:create` 或控制台改密（再次 seed 不会重置）
- 新模块：`modules/<名称>/` 导出 `module.Module` → `bootstrap/app.go` 的 `module.Register(...)` · [docs/modules.md](docs/modules.md)
- 生产数据库：Postgres 或 MySQL 8.0+ / MariaDB。MySQL 先用 `utf8mb4` 和不区分大小写的排序规则建库（`CREATE DATABASE … CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci`；MariaDB 10.10+ 用 `utf8mb4_uca1400_ai_ci`；不要用 `utf8mb4_unicode_ci`，它把不同的 emoji 和生僻字当成相等；越南语等重音区分词义的市场用 `utf8mb4_0900_as_ci`），再设 `DATABASE_URL=mysql://用户:密码@主机:3306/库名`（MariaDB 用 `mariadb://`），详见上文 “MySQL or MariaDB”
- 多租户：[docs/tenancy.md](docs/tenancy.md) · 安全：[docs/security.md](docs/security.md) · 贡献：[CONTRIBUTING.md](CONTRIBUTING.md)
