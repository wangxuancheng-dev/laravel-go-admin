# Laravel Go Admin

Open-source **SaaS admin base** on [Laravel Go](https://laravel.com/go/) (0.x) + Inertia + React + shadcn-style UI + TanStack Table.

Capability tiers: **core** (RBAC admin) / **modules** (in-process plugins) / **tenancy** (DB-per-tenant dual console).

## Demo accounts

| Email | Password | Role |
|-------|----------|------|
| `admin@example.com` | `Admin123` | Administrator (all permissions) |
| `demo@example.com` | `Demo1234` | Editor (dashboard + articles) |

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

laravel migrate
laravel db:seed
laravel dev
```

Open http://127.0.0.1:8000 → login.

## Features

- Declarative in-process modules: each declares permissions, menus, migrations and routes per console
- RBAC: `authz.Permission` route middleware, roles/permissions loaded once per request, server-filtered menus
- Users / roles CRUD with uniqueness checks; the admin role and your own account are protected
- Operation log on every mutating request of a signed-in user
- Platform console: create tenant (database + first admin), suspend / resume, and queued migrate / backup / restore / delete with an operation history
- Platform operators managed in their own console (`admin`/`viewer` roles, `laravel admin:create`)
- Tenant-aware queue: every job binds a tenant or the platform database, checked at boot
- Session guard so a session never crosses tenants or consoles
- Feature tests covering auth, RBAC rules, articles, tenant jobs and the full tenant lifecycle including backup/restore/delete
- Tenancy scope guard (`go test ./tests/lint` + CI): business packages cannot import unscoped `cache` / `storage`, or call `rate` without `tenancy.Key`
- Chinese / English UI (`resources/js/lib/i18n.ts`, switch in the sidebar), confirm dialogs, mobile navigation
- Frontend tests with `npm test` (Vitest via `vp test`, jsdom)

## Tenancy

See [docs/tenancy.md](docs/tenancy.md). Set `TENANCY_ENABLED=true`, `PLATFORM_HOST`, and `TENANCY_BASE_DOMAIN`. Platform UI lives under `/platform/*`.

Local scope check: `go test ./tests/lint` or `pwsh ./scripts/check-tenancy-scope.ps1`. Optional pre-commit: `git config core.hooksPath .githooks`.

## Modules

See [docs/modules.md](docs/modules.md). Add a package under `modules/` that exports a `module.Module`, then list it in `module.Register(...)` in `bootstrap/app.go`.
## Docs

- [Modules](docs/modules.md)
- [Tenancy](docs/tenancy.md)
- [Directory layout](docs/directory-layout.md)
- [Roadmap](docs/roadmap.md)
- Laravel Go: https://laravel.com/go/docs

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

- 新增模块：在 `modules/<名称>/` 导出 `module.Module`（权限、菜单、迁移、路由、演示数据），再加到 `bootstrap/app.go` 的 `module.Register(...)` 里，顺序即菜单顺序。详见 [docs/modules.md](docs/modules.md)。
- 多租户：设置 `TENANCY_ENABLED=true`、`PLATFORM_HOST`、`TENANCY_BASE_DOMAIN`；在平台控制台创建租户时会建库、迁移、同步权限并创建首个管理员。详见 [docs/tenancy.md](docs/tenancy.md)。
- 队列多租户：任务嵌入 `tenancy.Job`（租户库）或 `tenancy.PlatformJob`（平台库），派发时自动携带租户，worker 端自动切库；未声明的任务启动时直接报错。
- 平台运维：迁移 / 备份 / 恢复 / 删除租户都走队列并记录在租户详情页；恢复与删除要求先暂停租户，删除前自动做最终备份。备份可存本地或 S3/R2（`TENANT_BACKUP_DISK`），按 `TENANT_BACKUP_KEEP` 保留最近 N 份，`TENANT_BACKUP_DAILY=true` 时每天 03:00 自动备份所有正常租户。`laravel tenants:migrate` 批量迁移所有租户。
- 租户解析缓存：按域名缓存租户 1 分钟，暂停 / 恢复 / 删除租户时自动清除；生产请用共享缓存（`CACHE_STORE=database` 或 `redis`），队列里的变更才能立即同步到 Web 进程。
- 租户隔离：缓存用 `tenancy.Cache(ctx)`、限流等键用 `tenancy.Key(ctx, ...)`、文件路径用 `tenancy.FilePath(ctx, ...)`，避免不同租户互相覆盖。
- 前端：中英文切换（默认跟随浏览器语言），框架校验信息也会翻译；危险操作使用确认对话框，删除租户需输入租户代码；移动端有顶部导航。`npm test` 运行前端测试。
- 平台管理员：`laravel admin:create` 创建首个平台管理员；平台控制台下有独立的用户 / 角色 / 日志页（内置 `viewer` 只读角色）。