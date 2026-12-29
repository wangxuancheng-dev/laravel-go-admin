# Deploy

Ship a compiled binary (or container image), front-end assets, and process env. Views and migrations are **embedded** — you do not need `resources/` on the server.

Default install is a **single console** (tenancy off). Turn tenancy on only when you need platform + workspace hosts; see [tenancy.md](tenancy.md).

Pick one path below. Environment variables and the checklist are shared.

| Option | Best when | In this repo |
|--------|-----------|--------------|
| [Binary](#binary) | VM / bare metal, systemd + reverse proxy | `go build` + `npm run build` |
| [Docker Compose](#docker-compose) | Single host, Postgres + Redis beside the app | [`Dockerfile`](../Dockerfile), [`docker-compose.yml`](../docker-compose.yml) |
| [Kubernetes](#kubernetes) | Multi-node, your own cluster / Helm | Principles + [minimal manifests](./deploy/k8s/) (not a full chart) |
| [Laravel Cloud](#laravel-cloud) | Managed host — no systemd / cron of your own | Optional; follow framework + Cloud docs |

## What every deploy needs

| Piece | Role |
|-------|------|
| App binary / image | HTTP server and CLI (`migrate`, `queue:work`, `schedule:work`, …) |
| Config | `.env` or process / Secret env; keep `APP_KEY` stable across deploys |
| `public/build/` | Vite assets (`npm run build`); baked into the Docker image |
| `bootstrap/ssr/` | Only with [server-side rendering](#server-side-rendering) |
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
SERVER_BODY_TIMEOUT=120   # idle seconds while a request body arrives; raise for large uploads
TRUSTED_PROXIES=10.0.0.0/8   # proxy CIDR; see .env.example
PASSWORD_BREACH_CHECK=hibp
DATABASE_URL=postgres://… # or mysql:// / mariadb://
```

Production boot (`prodguard`) refuses `APP_DEBUG=true`, empty `APP_KEY`, file/array cache or session drivers, and incomplete tenancy host settings. More: [security.md](security.md).

With tenancy on, also set `TENANCY_ENABLED`, `PLATFORM_HOST`, `TENANCY_BASE_DOMAIN`, and use a **shared** cache so every replica sees the same host→tenant map.

### Processes

Same binary (or image), three roles, plus an optional Node process for [server-side rendering](#server-side-rendering) — matches the framework [deployment](https://laravel.com/go/docs/deployment) guide (`queue:work` + scheduler beside the HTTP server):

| Role | Command | Notes |
|------|---------|-------|
| Web | `./laravel-go-admin` | Serves HTTP (default listen `127.0.0.1:8000`; use `SERVER_HOST=0.0.0.0` in containers) |
| Queue | `./laravel-go-admin queue:work --queue=fast,tenant,slow,default` | Skip if `QUEUE_CONNECTION=sync`. Scale by adding replicas; for heavy tenant schedules prefer separate processes listening only on `fast` or `tenant`. For scale and `TENANT_SCHEDULE_SHARDS`, see [tenancy.md](tenancy.md#per-tenant-timed-work-moduletenantschedules). |
| Scheduler | See below | Framework default on a VM: **cron** every minute. Containers without cron: long-lived `schedule:work` |

**Scheduler (official pattern on a server):**

```cron
* * * * * cd /path/to/app && ./laravel-go-admin schedule:run >> /dev/null 2>&1
```

**Scheduler (Compose / Kubernetes):** run `./laravel-go-admin schedule:work` as its own process (same effect without installing cron). After a deploy that uses sub-minute tasks, also run `schedule:interrupt` so an in-flight `schedule:run` does not keep the old binary for the rest of the minute.

On cutover (simple path for development or when a short pause is fine):

```shell
./laravel-go-admin migrate --force   # production prompts without --force
./laravel-go-admin queue:restart     # workers finish current jobs, then exit for the supervisor
```

For production after go-live, prefer [Smooth upgrades](#smooth-upgrades). Seed only when intentional. Multi-machine shared cache / sessions / disks: [tenancy.md § Production notes](tenancy.md#production-notes) (applies with tenancy off too).

### Server-side rendering

Optional. Without it, titles, descriptions and the sitemap still work, but a page's body appears only once the browser runs JavaScript, which some crawlers (Baidu's, for one) rarely do. Turn it on when a workspace lets search engines list its visitors' pages.

1. Build with `npm run build:ssr` instead of `npm run build`. It also writes `bootstrap/ssr/`, which needs Node 22 but no `node_modules`.
2. Run `node bootstrap/ssr/app.js` beside the web process, from the same build, and restart it on every deploy.
3. Set `INERTIA_SSR=true`, and `INERTIA_SSR_URL` when the server isn't at `http://127.0.0.1:13714`.

Never expose port 13714: the server has no authentication, and its `/shutdown` route stops it. It listens on `127.0.0.1` unless `SSR_HOST` was set **while building**, as the Docker image does for its private network. If it is down, or takes over 5 seconds, pages render in the browser as before and the failure is logged.

### Smooth upgrades

Applies to [Binary](#binary), [Docker Compose](#docker-compose), and [Kubernetes](#kubernetes) (and blue/green or rolling cutovers): web, queue, and scheduler share one binary (or image) and one set of databases. Releases can be nearly seamless when migrations stay **additive** (new tables/columns with defaults). Dropping columns, renames, or changing job payloads need a two-step release, or wait until every old process has stopped.

Recommended order (blue/green or rolling):

1. **Start the new binary** (green). The old one (blue) may keep running briefly. With additive migrations, both versions should work on a schema that has not dropped columns yet.
2. **Shift traffic** to green and stop blue’s web. Run `queue:restart` (or stop old workers) so in-flight jobs finish, then bring workers up on the new binary.
3. **Migrate**  
   - Platform: `./laravel-go-admin migrate --force`  
   - Tenancy: see “Upgrade some tenants only” below, or migrate all with `tenants:migrate`
4. If you use sub-minute schedules, run `schedule:interrupt` so an old `schedule:run` does not hold the rest of the minute.

`SIGTERM` drains HTTP (about 20s by default; see `SERVER_SHUTDOWN_TIMEOUT`). Queue jobs live in the platform database, so a graceful restart does not lose the queue; incompatible job types or payloads still fail — keep job shapes forward-compatible.

Blue/green still shares Postgres / Redis / the queue and `APP_KEY`: traffic cutover is clean, but old processes must not keep running against a schema that already dropped columns or changed job formats.

#### Upgrade some tenants only

With tenancy on, the platform database migrates once; **each tenant database** can be migrated on its own (operation kind `migrate`, never alongside backup/restore of the same tenant). Use that to canary a few workspaces before the rest.

- **Platform console:** select tenants and queue migrations (up to 100 at a time); with none selected, behaviour matches queuing every migratable tenant. Watch progress under Operations filtered by `migrate`.
- **CLI for everyone** (usual after deploy):

```shell
./laravel-go-admin tenants:migrate          # run here, one tenant after another
./laravel-go-admin tenants:migrate --queue  # workers run them in parallel; listen to tenant/slow queues
./laravel-go-admin tenants:status           # see who is still behind on schema
```

Tenants you have not migrated yet still run the **same new binary**. Partial tenant migration is safe only when **new code tolerates the old tenant schema** (typically additive migrations). If a release hard-requires new tables or columns, finish every tenant soon, or ship a first release that only adds schema and does not depend on it yet.

With tenancy off there is no per-tenant database — one `migrate` covers everything.

### Reverse proxy

Terminate TLS at nginx / Caddy / ALB / Ingress. Set `APP_URL` to the public HTTPS origin and `TRUSTED_PROXIES` to the proxy network (this app maps that env into `m.TrustedProxies` in `bootstrap/app.go`) so `r.IP()`, Secure cookies, allowlists, and rate limits see the client.

- Separate domains for staff and visitors, with an IP allowlist at the CDN: [tenancy.md](tenancy.md#one-domain-for-staff-another-for-visitors).
- Keep `SESSION_DOMAIN` empty unless consoles must share cookies.
- Custom tenant domains + on-demand TLS: [tenancy.md § Custom domains](tenancy.md#custom-domains--automatic-https) (`/internal/tls/ask` must stay private).
- Framework health route: `/up`. This app also exposes `/healthz` (liveness) and `/readyz` (readiness with dependency checks).
- `SIGTERM` drains in-flight requests (default ~20s; override with `SERVER_SHUTDOWN_TIMEOUT`).

### Member app builds

Operators build a workspace's Android app from its page in the platform console; one or more separate build computers do the work. They poll the platform over HTTPS, so they need no public address and no entry in this app's configuration.

On the servers:

- Let the proxy pass packages: nginx refuses bodies over 1 MB by default, so set `client_max_body_size 200m;`.
- With several web servers, point `FILES_DISK` at shared storage: packages are stored there.
- Back up both the platform database and `APP_KEY`, apart from each other. Apps' signing keys are in the database, encrypted with `APP_KEY`; without either, no app can be updated in its store. Also download each app's key from its page after its first build.
- Create one API client per build computer (`/platform/api-clients`): a service account with only the scope `app-builds:run`, limited to the computer's IP. It can read every app's signing key. Add that IP to the console's allowlist, if there is one.

On each build computer, install Git, Node 24, JDK 21 and the Android SDK, then:

```shell
git clone https://github.com/wangxuancheng-dev/laravel-go-admin-app.git /opt/laravel-go-admin-app
cd /opt/laravel-go-admin-app && npm ci
cp agent.env.example agent.env   # platform address, API client key, SDK folder
chmod 600 agent.env
```

```ini
# /etc/systemd/system/app-builds.service — on Windows, a scheduled task at startup that runs `npm run agent`
[Unit]
Wants=network-online.target
After=network-online.target

[Service]
User=builder
WorkingDirectory=/opt/laravel-go-admin-app
ExecStart=/usr/bin/npm run agent
Restart=always
RestartSec=30

[Install]
WantedBy=multi-user.target
```

The user needs to own the folder. Run one agent per folder; each builds one app at a time, and an app's own builds run one after another. A build whose computer stops counts as failed after an hour; queue it again. To update: `git pull && npm ci`, then restart the service.

### Checklist

- [ ] `APP_ENV=production`, `APP_DEBUG=false`, strong `APP_KEY`, HTTPS `APP_URL`
- [ ] Shared `CACHE_STORE` and `SESSION_DRIVER` (`database` or `redis`)
- [ ] `PASSWORD_BREACH_CHECK=hibp`
- [ ] Assets present (`public/build/` or image that includes them)
- [ ] `TRUSTED_PROXIES` behind a proxy; `SERVER_HOST=0.0.0.0` when the process must bind all interfaces
- [ ] `SERVER_BODY_TIMEOUT` long enough for large media uploads (this app uses 120)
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
npm ci
npm run build
go build -o laravel-go-admin .
# Cross-compile example (build on macOS/Windows for a Linux server):
# $env:GOOS = "linux"; $env:GOARCH = "amd64"; go build -o laravel-go-admin .
```

Place on the server:

- `laravel-go-admin`
- `.env`
- `public/` (with `public/build/`)
- `bootstrap/ssr/`, with [server-side rendering](#server-side-rendering)
- writable `storage/`

Layout detail: [security.md § Binary deploy](security.md#binary-deploy).

### systemd + cron (sketch)

Web and queue as units; scheduler via cron (framework default):

```ini
# /etc/systemd/system/laravel-go-admin.service
[Service]
WorkingDirectory=/opt/laravel-go-admin
EnvironmentFile=/opt/laravel-go-admin/.env
ExecStart=/opt/laravel-go-admin/laravel-go-admin
Restart=always

# laravel-go-admin-queue.service — ExecStart=… queue:work --queue=fast,tenant,slow,default
# laravel-go-admin-ssr.service (optional) — ExecStart=/usr/bin/node bootstrap/ssr/app.js
```

```cron
* * * * * cd /opt/laravel-go-admin && ./laravel-go-admin schedule:run >> /dev/null 2>&1
```

Or replace cron with a third unit running `schedule:work`. Put nginx/Caddy in front; do not expose the Go port publicly if the proxy terminates TLS.

**Upgrades:** when replacing the binary and restarting web / queue / scheduler (`systemctl restart` or equivalent), follow [Smooth upgrades](#smooth-upgrades): cut traffic to the new binary and stop old workers before destructive migrations; with additive migrations you may run platform `migrate --force` around the restart, then `queue:restart`. With tenancy, use the console selection or `tenants:migrate`.

---

## Docker Compose

Root [`Dockerfile`](../Dockerfile) builds a static Go binary and copies `public/` (including Vite output). [`docker-compose.yml`](../docker-compose.yml) runs:

| Service | Role |
|---------|------|
| `app` | Web (`CMD` of the image), `/readyz` healthcheck, `app_storage` volume |
| `ssr` | [Server-side rendering](#server-side-rendering), the Dockerfile's `ssr` stage; on by default here, with no published port |
| `queue` | `queue:work --queue=fast,tenant,slow,default` |
| `scheduler` | `schedule:work` (container stand-in for cron `schedule:run`) |
| `postgres` / `redis` | Local dependencies (override URLs for managed DB/Redis in real deploys) |

```powershell
docker compose up --build -d
docker compose exec app /app/laravel-go-admin migrate --force
```

Fine for first install or when a short pause is acceptable. **Production upgrades** still follow [Smooth upgrades](#smooth-upgrades): bring up `app` / `queue` / `scheduler` on the new image, then stop the old containers; run destructive schema changes only after old workers have drained. A single-host `compose up --build -d` replaces all three services together — still wait for old workers to exit before dropping columns, and run `tenants:migrate` when needed.

Compose injects `CACHE_STORE` / `QUEUE_CONNECTION` / `SESSION_DRIVER=redis` and points `DATABASE_URL` at the `postgres` service. Merge your secrets via `.env` / `env_file`; set production `APP_URL`, `APP_KEY`, and `TRUSTED_PROXIES` when a host proxy sits in front.

Notes:

- One host sharing the `app_storage` volume is fine for trials. For several app replicas, move files to S3-style disks (see tenancy production notes).
- Image default `APP_ENV=production` and `SERVER_HOST=0.0.0.0`.
- The image carries the Postgres 16 client for tenant backups. With another server version, change `postgresql-client-16` in the Dockerfile to match; MySQL / MariaDB tenants need `mysqldump` and `mysql` added.
- Postgres and Redis are published on 127.0.0.1 only; reach them from elsewhere through an SSH tunnel.
- Observability stack is separate: `docker compose -f docker-compose.observability.yml up -d` — [observability.md](observability.md).

---

## Kubernetes

No Helm chart ships with the repo. Treat the app as **three Deployments** (or one Deployment + two workers) of the **same image**, different `command`:

| Workload | `command` |
|----------|-----------|
| web | `["/app/laravel-go-admin"]` |
| queue | `["/app/laravel-go-admin", "queue:work", "--queue=fast,tenant,slow,default"]` |
| scheduler | `["/app/laravel-go-admin", "schedule:work"]` — **replicas: 1** (stand-in for cron `schedule:run`; tasks also use `OnOneRunner()`) |

Shared requirements:

- **Secret / ConfigMap** for the same env as [.env](#environment) (`APP_KEY`, `DATABASE_URL`, `REDIS_URL`, `TRUSTED_PROXIES`, …).
- **External** Postgres and Redis (or operators); do not rely on Compose-only service DNS in the cluster.
- **Files**: PVC only if a single web replica; otherwise object storage for `FILES_DISK` / `PUBLIC_FILES_DISK` / `TENANT_BACKUP_DISK`.
- **SSR** (optional): the example runs it as a second container in the web pod, from the image `docker build --target ssr` makes. Drop it and `INERTIA_SSR` if you don't need it.
- **Probes** on the web pod: liveness `GET /healthz`, readiness `GET /readyz`.
- **Service + Ingress** (or Gateway) terminating TLS; set `APP_URL` and `TRUSTED_PROXIES` to the Ingress CIDR / mesh.
- Rollout: prefer [Smooth upgrades](#smooth-upgrades) (cut traffic and stop old workers before destructive schema changes). With additive migrations you may run platform `migrate --force` around cutover; then `queue:restart`. With tenancy, use the console selection or `tenants:migrate` (optional `--queue`).

Minimal starter manifests (edit image, secrets, host): [`docs/deploy/k8s/`](./deploy/k8s/). They are examples, not a supported production chart.

```powershell
# after editing image + secret
kubectl apply -f docs/deploy/k8s/
```

---

## Laravel Cloud

[Laravel Cloud](https://laravel.com/cloud) is the framework’s managed path: push to Git, Cloud builds, migrates, and rolls out. Use it when you do **not** want to run web / queue / cron yourself. This repo’s default docs still assume self-hosting; Cloud is optional.

On the Cloud environment, set build and deploy commands (same shape as the framework [deployment guide](https://laravel.com/go/docs/deployment#deploying-to-laravel-cloud)):

```shell
# Build
npm ci && npm run build
go build -o app .

# Deploy
./app migrate --force
```

Cloud notes that matter for this app:

- Cloud sets listen address / port and trusts its proxies — you normally skip `SERVER_HOST` / `SERVER_PORT` / hand-rolled `TRUSTED_PROXIES`.
- Enable the environment **Scheduler** toggle so Cloud runs `schedule:run` every minute (no cron unit of your own).
- For managed queues, set `QUEUE_CONNECTION=cloud` per the framework queues guide; otherwise keep a worker-capable connection you configure in Cloud.
- Prefer Cloud object storage (or any S3-compatible disk) for uploads — local `storage/` does not survive multi-instance or redeploy the way a shared disk does.
- **Tenancy:** still set `TENANCY_ENABLED`, `PLATFORM_HOST`, `TENANCY_BASE_DOMAIN`, and a **shared** `CACHE_STORE` when you turn multi-tenant on; custom domains and `/internal/tls/ask` stay your concern if you use them.
- This app’s `prodguard` still applies: production needs a real `APP_KEY`, `APP_DEBUG=false`, and non-file/array cache & session drivers.

Full Cloud product docs: [laravel.com/cloud/docs](https://laravel.com/cloud/docs). Do not duplicate them here.

---

## Related

- Framework: [Deployment](https://laravel.com/go/docs/deployment) (also `docs/deployment.md` on the installed `go.laravel.com` module) — build, `/up`, graceful stop, cron `schedule:run`, Laravel Cloud
- [security.md](security.md) — headers, allowlists, binary layout
- [tenancy.md](tenancy.md) — multi-host and multi-machine; tenant `migrate` operations and `tenants:migrate`
- [observability.md](observability.md) — traces and metrics in production
- [getting-started.md](getting-started.md) — local install
