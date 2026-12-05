# Laravel Go Admin

Open-source **SaaS admin base** on [Laravel Go](https://laravel.com/go/) (0.x) + Inertia + React + shadcn-style UI + TanStack Table.

Capability tiers: **core** (RBAC admin) / **modules** (in-process plugins) / **tenancy** (DB-per-tenant dual console).

## Screenshots

| Login | Platform console |
|-------|------------------|
| ![Login](docs/screenshots/login.png) | ![Platform console](docs/screenshots/console.png) |

| Tenants | Users |
|---------|-------|
| ![Tenants](docs/screenshots/tenants.png) | ![Users](docs/screenshots/users.png) |

## Login (after `laravel db:seed`)

| Email | Password | Role |
|-------|----------|------|
| `admin@example.com` | `Admin123` | Administrator |
| `demo@example.com` | `Demo1234` | Editor (tenancy off) / viewer (platform, tenancy on) |

| Mode | Open | Notes |
|------|------|-------|
| Tenancy **off** (default) | http://127.0.0.1:8000/login | Single tenant console |
| Tenancy **on** | http://platform.localhost:8000/login | `127.0.0.1` / bare `localhost` → **404** (unknown host). Tenant apps: `http://{code}.localhost:8000/login` after you create a tenant |

Seed creates these users only if missing — re-running seed never overwrites passwords. With tenancy on that database is the **platform**; each new tenant gets its own first admin from the create form (not these emails). Locally, if the documented password fails, create another with `laravel admin:create` or change it in the UI.

## Stack

| Layer | Choice |
|-------|--------|
| Backend | Laravel Go (`go.laravel.com`) |
| Frontend | Inertia + React + TypeScript + Tailwind |
| UI | shadcn-style components (in-repo) |
| Tables | TanStack Table v8 |
| Auth | Session login + permission middleware |
| Modules | Declarative in-process registry (`internal/module`, `modules/*`) |
| Tenancy | Optional DB-per-tenant (platform + tenant consoles) |
| DB (default) | **SQLite** (`storage/database.sqlite`) |
| Optional | Docker Compose Postgres (+ sample tenant DBs) + Redis |

## Requirements

- Go **1.27.1+** (or `GOTOOLCHAIN=go1.27.1`)
- Node.js 20+
- Laravel CLI (`%USERPROFILE%\.laravel\bin`)

## Quick start (single-DB / tenancy off)

```powershell
cd F:\www\laravel-go-admin
$env:GOTOOLCHAIN = "go1.27.1"
$env:Path = "$env:USERPROFILE\.laravel\bin;$env:Path"
copy .env.example .env   # first clone only; keep APP_KEY stable

laravel migrate
laravel db:seed
npm install
laravel dev
```

Open http://127.0.0.1:8000/login with `admin@example.com` / `Admin123`.

### Tenancy on (local)

In `.env`:

```ini
TENANCY_ENABLED=true
PLATFORM_HOST=platform.localhost
TENANCY_BASE_DOMAIN=localhost
```

Then migrate, seed, and `laravel dev`. Sign in at http://platform.localhost:8000/login (same seed passwords). `127.0.0.1` / bare `localhost` return **404** when tenancy is on. Details: [docs/tenancy.md](docs/tenancy.md).

### Durable workflow sample

Needs a worker that can delay jobs (`QUEUE_CONNECTION=database` / `redis` / `sqs`):

```powershell
laravel queue:work
# other terminal
laravel workflow:demo
laravel workflow:show <run-id>
```

`demo.ping` logs, sleeps (default 5s), then logs again. Framework docs: https://laravel.com/go/docs (Workflows).

### Production checklist (security defaults)

Before exposing the app: `APP_ENV=production`, `APP_DEBUG=false`, HTTPS `APP_URL`, strong `APP_KEY`, shared cache (`CACHE_STORE=database` or `redis`), `PASSWORD_BREACH_CHECK=hibp`. Binary deploy needs the binary + `.env` + `public/` (with Vite `build/`) + writable `storage/`; set `SERVER_HOST=0.0.0.0` when needed and `TRUSTED_PROXIES` behind nginx/ALB. Run web, `queue:work`, and `schedule:run` as separate processes (workers scale out; keep one scheduler). Production enables HSTS + CSP via `SecurityHeaders`. Webhook URLs are SSRF-checked; API traffic is quota-limited by plan. Full notes: [docs/security.md](docs/security.md), multi-host queue/scheduler: [docs/tenancy.md](docs/tenancy.md#production-notes).

## Features

- Declarative in-process modules: each declares permissions, menus, migrations and routes per console (`articles`, `tasks`, `settings` samples)
- RBAC: `authz.Permission` route middleware, roles/permissions loaded once per request, server-filtered menus
- Users / roles CRUD with uniqueness checks; the admin role and your own account are protected
- Operation log on mutating signed-in requests, with day/timezone filters and **CSV export**
- Workspace **Settings** module (site name, support email, default timezone) — web + `/api/v1`
- Platform console: create tenant (database + first admin), suspend / resume, queued migrate / backup / restore / delete with history
- Platform operators (`admin`/`viewer`, `laravel admin:create`); tenant-aware queue jobs checked at boot
- Session guard so a session never crosses tenants or consoles
- Tenancy scope guard (`go test ./tests/lint` + CI): no unscoped `cache` / `storage`, rate keys via `tenancy.Key`
- Chinese / English UI, confirm dialogs, mobile navigation; forgot/reset password; email verification
- Stateless `/api/v1` tokens, API client keys + scopes/service accounts, quotas, webhooks (HMAC + delivery log/retry)
- Tenant plans, optional backup encryption, impersonation, notifications bell, profile/avatar/sessions
- Durable workflow sample: `laravel workflow:demo` (`demo.ping` sleeps then logs; needs `queue:work`)
- Feature tests + `npm test` (Vitest)

## Tenancy

See [docs/tenancy.md](docs/tenancy.md). Local scope check: `go test ./tests/lint` or `pwsh ./scripts/check-tenancy-scope.ps1`. Optional pre-commit: `git config core.hooksPath .githooks`.

## Modules

See [docs/modules.md](docs/modules.md). Add a package under `modules/` that exports a `module.Module`, then list it in `module.Register(...)` in `bootstrap/app.go`.

## Docs

- [Modules](docs/modules.md)
- [Tenancy](docs/tenancy.md)
- [HTTP API](docs/api.md) ([OpenAPI](handlers/openapi/openapi.yaml) / `/api/v1/openapi.json`)
- [Security defaults](docs/security.md)
- [Directory layout](docs/directory-layout.md)
- [Roadmap](docs/roadmap.md)
- [Upgrading](UPGRADING.md)
- [Changelog](CHANGELOG.md)
- [Contributing](CONTRIBUTING.md)
- Laravel Go: https://laravel.com/go/docs

## Docker

```powershell
docker compose up --build
```

Runs `app` + `queue` (queues `slow,default`) + Postgres + Redis. Copy `.env.example` to `.env`, set `APP_KEY`, then migrate/seed against the Compose Postgres URL.

## Postgres demo

```powershell
docker compose up -d postgres
# set DATABASE_URL=postgres://postgres:postgres@127.0.0.1:5432/laravel_go_admin
laravel migrate
laravel db:seed
```

Init script also creates `tenant_acme` and `tenant_beta` databases for provision demos.

## License

MIT — see `LICENSE.md`.

---

## 中文

开源 SaaS 管理后台底座：双控制台（平台 + 租户）、进程内声明式模块插件、可选的每租户独立数据库。本地默认 SQLite、单库、只开租户控制台。

```powershell
laravel migrate
laravel db:seed
laravel dev
```

**登录（首次 `db:seed` 写入；再次 seed 不会改已有密码）**

| 邮箱 | 密码 |
|------|------|
| `admin@example.com` | `Admin123` |
| `demo@example.com` | `Demo1234` |

- 默认（多租户关）：http://127.0.0.1:8000/login
- 多租户开：http://platform.localhost:8000/login（访问 `127.0.0.1` 会 **404**）。`.env` 示例：`TENANCY_ENABLED=true`、`PLATFORM_HOST=platform.localhost`、`TENANCY_BASE_DOMAIN=localhost`
- 文档密码对不上时：`laravel admin:create` 或在控制台改密，不要指望再 seed 重置
- 新增模块：在 `modules/<名称>/` 导出 `module.Module`（权限、菜单、迁移、路由、演示数据），再加到 `bootstrap/app.go` 的 `module.Register(...)` 里，顺序即菜单顺序。详见 [docs/modules.md](docs/modules.md)。内置样例含文章、任务、工作区设置；操作日志可导出 CSV。
- 贡献与安全默认：[CONTRIBUTING.md](CONTRIBUTING.md)、[docs/security.md](docs/security.md)。
- 多租户：在平台控制台创建租户时会建库、迁移、同步权限并创建首个管理员（表单里填的账号，不是上面的演示邮箱）。详见 [docs/tenancy.md](docs/tenancy.md)。
- 队列多租户：任务嵌入 `tenancy.Job`（租户库）或 `tenancy.PlatformJob`（平台库），派发时自动携带租户，worker 端自动切库；未声明的任务启动时直接报错。
- 持久化工作流样例：另开 `laravel queue:work`，再 `laravel workflow:demo` / `laravel workflow:show <run-id>`（`demo.ping`：打日志 → sleep → 再打日志）。
- 平台运维：迁移 / 备份 / 恢复 / 删除租户都走队列并记录在租户详情页；恢复与删除要求先暂停租户，删除前自动做最终备份。备份可存本地或 S3/R2（`TENANT_BACKUP_DISK`），按 `TENANT_BACKUP_KEEP` 保留最近 N 份，`TENANT_BACKUP_DAILY=true` 时每天 03:00 自动备份所有正常租户。`laravel tenants:migrate` 批量迁移所有租户。
- 租户解析缓存：按域名缓存租户 1 分钟，暂停 / 恢复 / 删除租户时自动清除；生产请用共享缓存（`CACHE_STORE=database` 或 `redis`），队列里的变更才能立即同步到 Web 进程。
- 租户隔离：缓存用 `tenancy.Cache(ctx)`、限流等键用 `tenancy.Key(ctx, ...)`、文件路径用 `tenancy.FilePath(ctx, ...)`，避免不同租户互相覆盖。
- 前端：中英文切换（默认跟随浏览器语言），框架校验信息也会翻译；危险操作使用确认对话框，删除租户需输入租户代码；移动端有顶部导航。`npm test` 运行前端测试。
- 也可手动创建平台管理员：`laravel admin:create`；平台控制台下有独立的用户 / 角色 / 日志页（内置 `viewer` 只读角色）。