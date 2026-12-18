# Getting started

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

Seed writes these users only if they are missing — re-running seed never resets passwords. If a local password drifted, use `laravel admin:create` or change it in the UI.

| Mode | URL | Notes |
|------|-----|-------|
| Tenancy **off** (default) | http://127.0.0.1:8000/login | Single console |
| Tenancy **on** | http://platform.localhost:8000/login | `127.0.0.1` / bare `localhost` → **404**. Tenant apps: `http://{code}.localhost:8000/login` |

With tenancy on, the seeded DB is the **platform**; each new tenant gets its first admin from the create form (not the emails above).

## Tenancy on (local)

```ini
TENANCY_ENABLED=true
PLATFORM_HOST=platform.localhost
TENANCY_BASE_DOMAIN=localhost
```

Migrate, seed, then `laravel dev`. Details: [Tenancy](./tenancy).

## Docs site (this site)

```powershell
cd docs
npm install
cd ..
npm run docs:dev
```

## What to read next

1. [Modules](./modules) — how features plug into the consoles
2. [Tenancy](./tenancy) — dual consoles and scoped resources
3. [Time and timezone](./timezone) — instants vs fixed wall-clock values, list range filters
4. [HTTP API](./api) — tokens, clients, public vs staff APIs
5. [Deploy](./deploy) — production build, processes, checklist
6. [Security](./security) / [Observability](./observability) — harden and monitor

App README (Docker, MySQL, CI badges): [GitHub README](https://github.com/wangxuancheng-dev/laravel-go-admin#quick-start).
