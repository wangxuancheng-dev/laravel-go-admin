# Deploy

Ship a compiled binary (or container image), front-end assets, and process env. Views and migrations are **embedded** — you do not need `resources/` on the server.

Default install is a **single console** (tenancy off). Turn tenancy on only when you need platform + workspace hosts; see [tenancy.md](tenancy.md).

Pick one path below. Environment variables and the checklist are shared.

| Option | Best when | In this repo |
|--------|-----------|--------------|
| [Binary](#binary) | VM / bare metal, systemd + reverse proxy | `go build` + `npm run build` |
| [Docker Compose](#docker-compose) | Single host, Postgres + Redis beside the app | [`Dockerfile`](../Dockerfile), [`docker-compose.yml`](../docker-compose.yml) |
| [Kubernetes](#kubernetes) | Multi-node, your own cluster / Helm | Principles + [minimal manifests](./deploy/k8s/) (not a full chart) |

## What every deploy needs

| Piece | Role |
|-------|------|
| App binary / image | HTTP server and CLI (`migrate`, `queue:work`, `schedule:work`, …) |
| Config | `.env` or process / Secret env; keep `APP_KEY` stable across deploys |
| `public/build/` | Vite assets (`npm run build`); baked into the Docker image |
| Writable `storage/` or object storage | Local disks, logs; prefer S3-style disks once you scale out |

### Environment

```ini
APP_ENV=production
APP_DEBUG=false
APP_KEY=base64:…          # strong; never rotate casually
APP_URL=https://example.com
CACHE_STORE=database      # or redis — never memory/file/array in production
SESSION_DRIVER=database   # or redis
SERVER_HOST=0.0.0.0
SERVER_PORT=8000
TRUSTED_PROXIES=10.0.0.0/8   # proxy CIDR; see .env.example
PASSWORD_BREACH_CHECK=hibp
DATABASE_URL=postgres://… # or mysql:// / mariadb://
```

Production boot (`prodguard`) refuses `APP_DEBUG=true`, empty `APP_KEY`, file/array cache or session drivers, and incomplete tenancy host settings. More: [security.md](security.md).

With tenancy on, also set `TENANCY_ENABLED`, `PLATFORM_HOST`, `TENANCY_BASE_DOMAIN`, and use a **shared** cache so every replica sees the same host→tenant map.

### Processes

Same binary (or image), three roles:

| Role | Command | Notes |
|------|---------|-------|
| Web | `./laravel-go-admin` | Serves HTTP |
| Queue | `./laravel-go-admin queue:work --queue=slow,default` | Skip if `QUEUE_CONNECTION=sync` |
| Scheduler | `./laravel-go-admin schedule:work` | Long-lived; runs due tasks every minute. One-shot alternative: cron `* * * * * … schedule:run` |

After a deploy that changes job code: `queue:restart`. Migrate on cutover: `migrate` (seed only when intentional).

Multi-machine shared cache / sessions / disks: [tenancy.md § Production notes](tenancy.md#production-notes) (applies with tenancy off too).

### Reverse proxy

Terminate TLS at nginx / Caddy / ALB / Ingress. Set `APP_URL` to the public HTTPS origin and `TRUSTED_PROXIES` to the proxy network so `r.IP()`, Secure cookies, allowlists, and rate limits see the client.

- Keep `SESSION_DOMAIN` empty unless consoles must share cookies.
- Custom tenant domains + on-demand TLS: [tenancy.md § Custom domains](tenancy.md#custom-domains--automatic-https) (`/internal/tls/ask` must stay private).
- Probes: `/healthz` (liveness), `/readyz` (readiness), `/up`.

### Checklist

- [ ] `APP_ENV=production`, `APP_DEBUG=false`, strong `APP_KEY`, HTTPS `APP_URL`
- [ ] Shared `CACHE_STORE` and `SESSION_DRIVER` (`database` or `redis`)
- [ ] `PASSWORD_BREACH_CHECK=hibp`
- [ ] Assets present (`public/build/` or image that includes them)
- [ ] `TRUSTED_PROXIES` behind a proxy; `SERVER_HOST=0.0.0.0` when the process must bind all interfaces
- [ ] Separate web, queue worker, and scheduler
- [ ] Postgres or MySQL/MariaDB for production data
- [ ] Optional: `SENTRY_DSN`; sampled `OTEL_*` + `METRICS_TOKEN` — [observability.md](observability.md)
- [ ] Optional realtime: keep `BROADCAST_CONNECTION=log` until needed — [realtime.md](realtime.md)

---

## Binary

Build on CI or a build host, copy artifacts to the server.

```powershell
$env:GOTOOLCHAIN = "go1.27.5"
$env:CGO_ENABLED = "0"
go build -o laravel-go-admin .
npm ci
npm run build
```

Place on the server:

- `laravel-go-admin`
- `.env`
- `public/` (with `public/build/`)
- writable `storage/`

Layout detail: [security.md § Binary deploy](security.md#binary-deploy).

### systemd (sketch)

Three units, same `WorkingDirectory` and `EnvironmentFile`:

```ini
# /etc/systemd/system/laravel-go-admin.service
[Service]
WorkingDirectory=/opt/laravel-go-admin
EnvironmentFile=/opt/laravel-go-admin/.env
ExecStart=/opt/laravel-go-admin/laravel-go-admin
Restart=always

# laravel-go-admin-queue.service — ExecStart=… queue:work --queue=slow,default
# laravel-go-admin-scheduler.service — ExecStart=… schedule:work
```

Put nginx/Caddy in front; do not expose the Go port publicly if the proxy terminates TLS.

---

## Docker Compose

Root [`Dockerfile`](../Dockerfile) builds a static Go binary and copies `public/` (including Vite output). [`docker-compose.yml`](../docker-compose.yml) runs:

| Service | Role |
|---------|------|
| `app` | Web (`CMD` of the image), `/readyz` healthcheck, `app_storage` volume |
| `queue` | `queue:work --queue=slow,default` |
| `scheduler` | `schedule:work` |
| `postgres` / `redis` | Local dependencies (override URLs for managed DB/Redis in real deploys) |

```powershell
docker compose up --build -d
docker compose exec app /app/laravel-go-admin migrate
```

Compose injects `CACHE_STORE` / `QUEUE_CONNECTION` / `SESSION_DRIVER=redis` and points `DATABASE_URL` at the `postgres` service. Merge your secrets via `.env` / `env_file`; set production `APP_URL`, `APP_KEY`, and `TRUSTED_PROXIES` when a host proxy sits in front.

Notes:

- One host sharing the `app_storage` volume is fine for trials. For several app replicas, move files to S3-style disks (see tenancy production notes).
- Image default `APP_ENV=production` and `SERVER_HOST=0.0.0.0`.
- Observability stack is separate: `docker compose -f docker-compose.observability.yml up -d` — [observability.md](observability.md).

---

## Kubernetes

No Helm chart ships with the repo. Treat the app as **three Deployments** (or one Deployment + two workers) of the **same image**, different `command`:

| Workload | `command` |
|----------|-----------|
| web | `["/app/laravel-go-admin"]` |
| queue | `["/app/laravel-go-admin", "queue:work", "--queue=slow,default"]` |
| scheduler | `["/app/laravel-go-admin", "schedule:work"]` — **replicas: 1** (tasks use `OnOneRunner()`, but one pod is enough) |

Shared requirements:

- **Secret / ConfigMap** for the same env as [.env](#environment) (`APP_KEY`, `DATABASE_URL`, `REDIS_URL`, `TRUSTED_PROXIES`, …).
- **External** Postgres and Redis (or operators); do not rely on Compose-only service DNS in the cluster.
- **Files**: PVC only if a single web replica; otherwise object storage for `FILES_DISK` / `PUBLIC_FILES_DISK` / `TENANT_BACKUP_DISK`.
- **Probes** on the web pod: liveness `GET /healthz`, readiness `GET /readyz`.
- **Service + Ingress** (or Gateway) terminating TLS; set `APP_URL` and `TRUSTED_PROXIES` to the Ingress CIDR / mesh.
- Rollout: run `migrate` as a Job or init step before switching traffic; then `queue:restart` if workers keep old code.

Minimal starter manifests (edit image, secrets, host): [`docs/deploy/k8s/`](./deploy/k8s/). They are examples, not a supported production chart.

```powershell
# after editing image + secret
kubectl apply -f docs/deploy/k8s/
```

---

## Related

- [security.md](security.md) — headers, allowlists, binary layout
- [tenancy.md](tenancy.md) — multi-host and multi-machine
- [observability.md](observability.md) — traces and metrics in production
- [getting-started.md](getting-started.md) — local install
