# Deploy

Ship a compiled binary, front-end assets, and process env. Views and migrations are **embedded** — you do not need `resources/` on the server.

Default install is a **single console** (tenancy off). Turn tenancy on only when you need platform + workspace hosts; see [tenancy.md](tenancy.md).

## What to ship

| Path | Role |
|------|------|
| Binary (`laravel-go-admin` or your name) | HTTP server and CLI (`migrate`, `queue:work`, …) |
| `.env` (or process environment) | Config; keep `APP_KEY` stable across deploys |
| `public/` including `public/build/` | Vite production assets (`npm run build`) |
| Writable `storage/` | Logs, local disks, SQLite if used |

Optional: shared object storage for `FILES_DISK` / `PUBLIC_FILES_DISK` / `TENANT_BACKUP_DISK` instead of machine-local disks. Details: [security.md § Binary deploy](security.md#binary-deploy).

## Build

```powershell
$env:GOTOOLCHAIN = "go1.27.5"
$env:CGO_ENABLED = "0"
go build -o laravel-go-admin .
npm ci
npm run build
```

Docker image (binary + `public/`): `docker compose up --build`, or build the root [`Dockerfile`](../Dockerfile). Compose already runs a separate `queue` service.

## Environment

Minimum before exposing the app:

```ini
APP_ENV=production
APP_DEBUG=false
APP_KEY=base64:…          # strong; never rotate casually
APP_URL=https://example.com
CACHE_STORE=database      # or redis — never memory/file/array in production
SESSION_DRIVER=database   # or redis
SERVER_HOST=0.0.0.0       # when not only listening on localhost behind a local proxy
SERVER_PORT=8000
TRUSTED_PROXIES=10.0.0.0/8   # proxy CIDR; see .env.example
PASSWORD_BREACH_CHECK=hibp
DATABASE_URL=postgres://… # or mysql:// / mariadb:// — prefer not SQLite in production
```

Production boot (`prodguard`) refuses `APP_DEBUG=true`, empty `APP_KEY`, file/array cache or session drivers, and incomplete tenancy host settings. More: [security.md](security.md).

With tenancy on, also set `TENANCY_ENABLED`, `PLATFORM_HOST`, `TENANCY_BASE_DOMAIN`, and use a shared cache so every process sees the same host→tenant map.

## Processes

Run three long-lived processes (same binary, different commands):

| Process | Command | Notes |
|---------|---------|-------|
| Web | `./laravel-go-admin` | Serves HTTP; set `SERVER_HOST` / `SERVER_PORT` as needed |
| Queue | `./laravel-go-admin queue:work --queue=slow,default` | Skip if `QUEUE_CONNECTION=sync` (jobs run in-request) |
| Scheduler | `./laravel-go-admin schedule:run` | One runner is enough; tasks use `OnOneRunner()` |

After a deploy that changes job code: `./laravel-go-admin queue:restart`. Migrate before or as part of cutover: `./laravel-go-admin migrate` (and seed only when intentional).

Multi-machine notes (shared cache, sessions, disks): [tenancy.md § Production notes](tenancy.md#production-notes) — most of that list also applies with tenancy off.

## Reverse proxy

Terminate TLS at nginx / Caddy / ALB and proxy to the Go process. Set `APP_URL` to the public HTTPS origin and `TRUSTED_PROXIES` to the proxy network so `r.IP()`, Secure cookies, allowlists, and rate limits see the client.

- Keep `SESSION_DOMAIN` empty unless consoles must share cookies.
- Custom tenant domains + on-demand TLS: [tenancy.md § Custom domains](tenancy.md#custom-domains--automatic-https) (`/internal/tls/ask` must stay private).

## Checklist

- [ ] `APP_ENV=production`, `APP_DEBUG=false`, strong `APP_KEY`, HTTPS `APP_URL`
- [ ] Shared `CACHE_STORE` and `SESSION_DRIVER` (`database` or `redis`)
- [ ] `PASSWORD_BREACH_CHECK=hibp`
- [ ] Binary + `.env` + `public/build/` + writable `storage/`
- [ ] `SERVER_HOST=0.0.0.0` when needed; `TRUSTED_PROXIES` behind a proxy
- [ ] Separate web, `queue:work`, and `schedule:run`
- [ ] Postgres or MySQL/MariaDB for production data (SQLite only for single-node trials)
- [ ] Optional: `SENTRY_DSN`; `OTEL_*` + `METRICS_TOKEN` with sampling — [observability.md](observability.md)
- [ ] Optional realtime: keep `BROADCAST_CONNECTION=log` until you need live updates — [realtime.md](realtime.md)

## Related

- [security.md](security.md) — headers, allowlists, binary layout
- [tenancy.md](tenancy.md) — multi-host and multi-machine
- [observability.md](observability.md) — traces and metrics in production
- [getting-started.md](getting-started.md) — local install
