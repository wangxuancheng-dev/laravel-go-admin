# Observability

Errors (`SENTRY_DSN`), traces (`OTEL_*`), and Prometheus metrics (`/metrics`)
are env-only. Leave them empty until a collector exists; an empty OTLP endpoint
records no spans.

This guide: **Getting started** (how to read the UIs) → **Local stack** (env +
Compose) → **Production** → **Troubleshooting** (when something is empty or
wrong). Framework span names and sampling: installed `tracing.md`. There is
**no video** in this repo.

| Signal | Config | Local UI | Production |
|--------|--------|----------|------------|
| Traces | `OTEL_EXPORTER_OTLP_ENDPOINT` | Jaeger `http://127.0.0.1:16686`; Grafana → Explore → Jaeger | Jaeger / Tempo / Sentry OTLP |
| Metrics | App `/metrics` | Grafana Dashboards → **Laravel Go Admin** (`admin`/`admin`) | Prometheus scrape + Grafana; `METRICS_TOKEN` |
| Errors | `SENTRY_DSN` | Sentry cloud / self-hosted | Same; separate from traces |

Console **Dashboard** pages are product UI, not an APM board.

Grafana port: Compose defaults to host **`3300`** (override with
`GRAFANA_PORT`). If the Docker mapping is `3000:3000`, open
`http://127.0.0.1:3000`. Trust
`docker compose -f docker-compose.observability.yml ps`.

---

## Getting started

Goal: see traces and charts first, then learn “dashboard spike → drill into one
trace”.

### Where to look

| I want… | Go to | How |
|---------|-------|-----|
| Where a request spent time | Explore → **Jaeger**, or http://127.0.0.1:16686 | Service `laravel-go-admin`; Min Duration can be `200ms` |
| Waterfall for a 5xx / failed job | Same | Tags `error=true`; open the red span |
| HTTP QPS, busiest routes, any 5xx | Dashboards → **Laravel Go Admin** | See [Reading the dashboard](#reading-the-dashboard) |
| Queue backlog | Same dashboard, `Queue jobs` | Whether `pending` / `reserved` keep rising |
| How many permanent failures per queue | Explore → **Prometheus** | `rate(queue_jobs_failed_total[5m])` (one series per `queue`) |
| Failed job list (name, queue, error text) | Console **Failed jobs** | Better than the dashboard for “which one” |
| Whether mail went out / where it stalled | Explore → **Jaeger** | Search Operation `mail.send`; details in [Mail delivery troubleshooting](#9-mail-delivery-troubleshooting) |

**Easy mix-up:** dashboard **Queue jobs ≠ queue failures** (backlog only). For
failures use `queue_jobs_failed_total`, error spans, or the Failed jobs page.

Grafana UI language: avatar → Profile → Preferences → Language.
**Panel titles** live in the dashboard JSON and do not auto-translate.

### Five-minute walkthrough

1. **Start the collectors** (can run beside the main Compose stack):

   ```powershell
   docker compose -f docker-compose.observability.yml up -d
   docker compose -f docker-compose.observability.yml ps
   ```

2. **Export from the app** (host `laravel dev` / `serve`): in `.env` set
   `OTEL_SERVICE_NAME=laravel-go-admin`,
   `OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318`,
   `OTEL_SDK_DISABLED=false`, and a `METRICS_TOKEN` that matches
   `docker/observability/metrics_token`. Restart web; keep `queue:work` running
   (`laravel dev` already starts it). Full detail: [Local stack](#local-stack).

3. **Real traffic**: sign in to the console and open a few list pages. Do not
   rely on `go test` alone (tests disable tracing).

4. **Read traces**: Explore → Jaeger → Service `laravel-go-admin` → Run query.
   Open one: root span is HTTP; DB / cache child spans are common underneath.

![Jaeger waterfall for GET /login](./screenshots/otel-jaeger.png)

5. **Read charts**: Dashboards → Laravel Go Admin, time range Last 15 minutes.
   If everything is No data, check http://127.0.0.1:9090/targets first —
   `host.docker.internal:8000` should be UP (`app:8000` DOWN is fine), then wait
   ~30 seconds.

Habit: **chart spike → note the time → Explore/Jaeger with the same range**.

### Reading the dashboard

Dashboard `Laravel Go Admin`
(`docker/observability/grafana/dashboards/app.json`) has four panels:

![Grafana Laravel Go Admin dashboard](./screenshots/otel-grafana.png)

| Panel | Shows | How to read |
|-------|-------|-------------|
| **HTTP request rate** | Requests/sec by HTTP status | `5xx` bump = server-error window; many `404`s = route/link issues |
| **HTTP requests by route** | Hottest method + route | Who is saturating traffic; match route names to slow traces |
| **Queue jobs** | Per-queue `pending` / `delayed` / `reserved` | Backlog; **not** failure counts |
| **Tenants by status** | Tenant counts (meaningful with multi-tenancy) | e.g. whether `ready` suddenly drops |

Start with Last 15 minutes / 1 hour; refresh can be 10s. Tiny values (e.g. 0.04
req/s) still count as “has data”, not No data.

### Finding slow requests and errors

**From a chart to one request (recommended):**

1. On the dashboard, note the time when 5xx rose or a route spiked.
2. Explore → **Jaeger**, align the time range, Service `laravel-go-admin`.
3. Errors: Tags `error=true`. Slow requests: set Min Duration `200ms` in the
   Jaeger UI, or sort results by Duration and open the longest.
4. In the waterfall, the **longest bar** child span is the main cost (often slow
   SQL, outbound HTTP, or mail).

**Multi-tenant filters (optional):** Tags such as `console=platform`,
`tenant.code=…`, `tenant.id=…`.

**N+1:** the same SQL span repeats many times inside one request.

**Queue failures (which queue / which job):**

| You need | Look at |
|----------|---------|
| Which queue | Span tag `messaging.destination.name`, or PromQL `queue` |
| Which job | Span Operation (e.g. `app/jobs.DeliverWebhook`), or Failed jobs Name |
| Error text | Failed jobs page, or app error logs with `attempt` |

Deeper steps: [Failed queue jobs](#5-failed-queue-jobs).

Custom spans: `tracing.Start(ctx, …)` (pass the request / command / job ctx
down). With multi-tenancy, HTTP/job spans carry `console`; tenant side also gets
`tenant.id` / `tenant.code`. Metrics intentionally omit per-tenant labels
(cardinality).

---

## Local stack

Compose: [`docker-compose.observability.yml`](../docker-compose.observability.yml).
It does **not** replace [`docker-compose.yml`](../docker-compose.yml).

### 1. Start collectors

```powershell
docker compose -f docker-compose.observability.yml up -d
```

| Service | Port |
|---------|------|
| Jaeger UI | http://127.0.0.1:16686 |
| OTLP HTTP | `127.0.0.1:4318` (framework appends `/v1/traces`) |
| Prometheus | http://127.0.0.1:9090 |
| Grafana | Default http://127.0.0.1:3300 (`admin`/`admin`; trust `GRAFANA_PORT` / `ps` for the mapping) |

Stop: `docker compose -f docker-compose.observability.yml down`. Add `-v` to wipe
Prometheus/Grafana volumes.

### 2. Point the app at them

Host binary / IDE on port 8000 — `.env`:

```ini
OTEL_SERVICE_NAME=laravel-go-admin
OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318
OTEL_SDK_DISABLED=false
# Local: keep every trace. Production must sample (see below).
# OTEL_TRACES_SAMPLER=parentbased_traceidratio
# OTEL_TRACES_SAMPLER_ARG=1

# Match docker/observability/metrics_token (Prometheus scrapes with this Bearer).
# Empty METRICS_TOKEN: comment out `authorization` in docker/observability/prometheus.yml.
METRICS_TOKEN=local-metrics-token
```

Restart web (and `queue:work` for job spans). Feature tests force
`OTEL_SDK_DISABLED=true` and do not export.

Prometheus scrapes `host.docker.internal:8000/metrics` and `app:8000/metrics`.
One UP is enough. Keep `docker/observability/metrics_token` in sync with
`METRICS_TOKEN` (or leave both empty and disable scrape auth).

### 3. Optional: main Compose + observability together

```powershell
docker compose -f docker-compose.yml -f docker-compose.observability.yml up -d --build
```

App/queue on the Compose network should use:

```ini
OTEL_EXPORTER_OTLP_ENDPOINT=http://jaeger:4318
OTEL_SERVICE_NAME=laravel-go-admin
```

Then follow [Getting started](#getting-started).

---

## Production reference

Same shape as local: app → OTLP collector; Prometheus scrapes `/metrics`;
Grafana or Sentry for people. Differences: auth, sampling, exposure.

### Traces

```ini
OTEL_SERVICE_NAME=laravel-go-admin
OTEL_EXPORTER_OTLP_ENDPOINT=https://otel.example.com:4318
OTEL_TRACES_SAMPLER=parentbased_traceidratio
OTEL_TRACES_SAMPLER_ARG=0.1
```

- Sample in production (~10%). Full volume only when debugging staging.
- Prefer Alloy / OTel Collector in front of Tempo/Jaeger for buffering and tail
  sampling.
- Sentry traces: `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` +
  `OTEL_EXPORTER_OTLP_TRACES_HEADERS` (see `tracing.md`); issues use
  `SENTRY_DSN`.

### Metrics

```ini
METRICS_TOKEN=long-random-secret
```

Scrapers send `Authorization: Bearer <token>`. Do not expose `/metrics` publicly
without the token. Example:

```yaml
scrape_configs:
  - job_name: laravel-go-admin
    metrics_path: /metrics
    scheme: https
    authorization:
      type: Bearer
      credentials_file: /etc/prometheus/metrics_token
    static_configs:
      - targets: ['app.internal:8000']
```

Series include `http_requests_total`, `queue_jobs`, `queue_jobs_failed_total`,
`queue_failed_jobs`, `tenants` (when tenancy is on). Gauges refresh ~30s in the
server process.

### Health (orchestrators, not APM)

| Path | Role |
|------|------|
| `/up`, `/healthz` | Liveness |
| `/readyz` | Ready when DB / queue / storage checks pass (details in platform System check) |

Outside console auth and IP allowlists. See `.env.example`.

### Server monitor (without Prometheus)

Platform **Maintenance → Servers** lists every process of the app on every
server: role and queues, CPU, memory, disk, database connections, version and
last report. It is off until an operator turns it on there; it needs tenancy,
since it lives in the platform console. With Prometheus and Alertmanager running
you don't need it.

Each web and `queue:work` process writes its row to the platform database every
30 seconds, and the scheduler every minute. Operators who can manage tenants,
and the platform's group chats, hear once when a problem lasts and once when it
is over: a web or worker process silent for 90 seconds, no web server, no
scheduler for 3 minutes, a queue no worker takes jobs from, more than 100
pending jobs on a queue for 5 minutes, memory 90% used for 5 minutes, or a disk
90% full. These notices are
sent directly rather than queued, so they arrive when no worker runs.

- Give each server its own hostname (`hostname:` in Compose, else the container
  id shows), and keep the servers' clocks in sync (NTP).
- Identical workers on one server share a row, online while any of them runs.
- Memory follows the container's limit (cgroup v2); CPU is the host's.
- Servers that don't run the app (database, Redis) aren't covered, and nothing
  can report when every server or the platform database is down: probe `/readyz`
  from another machine too.

### Sizing

Defaults target a **minimal 2C4G** host (web + `queue:work` + scheduler; Postgres
and Redis external):

| Host | Stack | Notes |
|------|-------|-------|
| **2C4G** | Prometheus/Grafana `512m`, Alertmanager `128m`; Jaeger optional | `retention.time=7d`; stop jaeger if you do not query traces; sample `0.05`–`0.1`; 1–2G swap recommended |
| **4C8G** | Full four-piece stack | Prometheus `1g`, `retention.time=15d`, sample `0.1` |
| **8C16G+** | Dedicated monitoring host or managed | Split monitoring from app; put OTel Collector in front |

### Checklist

- [ ] Collector reachable from every web and queue process
- [ ] `OTEL_TRACES_SAMPLER` set for production load
- [ ] `METRICS_TOKEN` set; scrape only from trusted network
- [ ] Grafana/Sentry access controlled; local `admin`/`admin` never reused
- [ ] Separate processes: web, `queue:work`, `schedule:run` (see [tenancy production notes](tenancy.md#production-notes))

---

## Troubleshooting

Jump by symptom; confirm each prior step before the next. Day-to-day reading:
[Getting started](#getting-started).

### 0. Pre-flight check

```powershell
docker compose -f docker-compose.observability.yml ps
```

- jaeger, prometheus, and grafana are all `running`.
- Grafana port matches the mapping (default `3300:3000`; if `3000:3000`, use
  `:3000`).
- `.env`: `OTEL_SERVICE_NAME`, `OTEL_EXPORTER_OTLP_ENDPOINT`,
  `OTEL_SDK_DISABLED=false`; `METRICS_TOKEN` matches
  `docker/observability/metrics_token`.
- Web and `queue:work` were restarted after `.env` changes.

### 1. No `laravel-go-admin` in Jaeger

1. `OTEL_SDK_DISABLED=false`; endpoint is `http://127.0.0.1:4318` (host) or
   `http://jaeger:4318` (inside Compose).
2. Need real HTTP; `go test` does not export.
3. Refresh the page; the Service dropdown can lag a few seconds.

### 2. Prometheus targets DOWN

Open http://127.0.0.1:9090/targets:

| Error | Cause | Fix |
|-------|-------|-----|
| `401 Unauthorized` | Token mismatch | Align `.env` and `docker/observability/metrics_token` |
| `connection refused` | Go not up or not on 8000 | Start the app and check the port |

`host.docker.internal:8000` = host Go; `app:8000` = Compose Go. One UP is enough
(host UP + compose DOWN is normal when the app runs on the host only):

![Prometheus targets: host UP, app DOWN](./screenshots/otel-prom-targets.png)

### 3. Grafana panels show No data

1. In Prometheus, query `http_requests_total`. Missing → go back to section 2.
2. If present → confirm the dashboard datasource is Prometheus and the time
   range covers when scrapes happened.
3. Metrics refresh ~30s; wait a bit after a cold start.
4. `Queue jobs` at all zeros may look almost flat but still has series; for
   failures query `queue_jobs_failed_total` instead.

### 4. Cannot find slow requests or errors

Follow [Finding slow requests and errors](#finding-slow-requests-and-errors)
first. Still nothing: confirm there was traffic in that window, the time range
matches, and Tags have no typos (`error=true` with no spaces).

### 5. Failed queue jobs

| Symptom | Entry | Meaning |
|---------|-------|---------|
| Backlog | Dashboard `Queue jobs` → `queue_jobs` | Still waiting or running |
| Permanent failure | `queue_jobs_failed_total`, `queue_failed_jobs`, Failed jobs page | Retries exhausted into `failed_jobs` |

1. Confirm `queue:work` is running; otherwise there are no job spans.
2. Failures by queue: Explore → Prometheus →
   `rate(queue_jobs_failed_total[5m])`.
3. One failure: Explore → Jaeger → `error=true`; check Operation,
   `messaging.destination.name`, tenant Tags.
4. List and text: console Failed jobs; search error logs for that time (includes
   `attempt`).

### 6. From dashboard to Jaeger (recap)

1. Frame the bad window on the dashboard.
2. Explore → Jaeger, same time, Service `laravel-go-admin`, Tags `error=true`
   when needed.
3. After drilling down, use sections 4 / 5.

### 7. Machine overloaded or too much data

- Local: `docker compose -f docker-compose.observability.yml stop jaeger`; start
  it again when needed.
- Production: must sample —
  `OTEL_TRACES_SAMPLER=parentbased_traceidratio`,
  `OTEL_TRACES_SAMPLER_ARG=0.1`.

### 8. Useful Prometheus queries

Explore → **Prometheus** (or http://127.0.0.1:9090 → Graph):

| Purpose | Query |
|---------|-------|
| Request rate by status | `sum by (status) (rate(http_requests_total[1m]))` |
| Metrics arriving at all | `http_requests_total` |
| Queue backlog | `queue_jobs` |
| Permanent failures by queue | `rate(queue_jobs_failed_total[5m])` |
| Failures on default queue only | `rate(queue_jobs_failed_total{queue="default"}[5m])` |
| Rows in failed_jobs | `queue_failed_jobs` |
| Tenant counts | `tenants` |

### 9. Mail delivery troubleshooting

| Source | `mail.send` span | `mail sent` log | HTTP child span |
|--------|------------------|-----------------|-----------------|
| Tenant custom SMTP (`mailer=workspace`) | Yes | Yes | No (SMTP TCP) |
| Platform SMTP account (`mailer=platform`) | Yes | Yes | No |
| Fallback `MAIL_MAILER` (resend / ses, etc.) | Yes (may nest) | One per layer | Often |
| Admin “send test mail” | No | No | No (hits transport directly) |

1. `mail sent` is a **debug** log; default `LOG_LEVEL=info` hides it — set
   `debug` temporarily when investigating.
2. Jaeger: Operation `mail.send`; Tags `mail.mailer=workspace|platform`; match
   `mail.message.id` to logs.
3. Spans/logs do not expose the SMTP hostname; on failure check `last_error` in
   the DB or `laravel.Report`.
4. “Test mail” success/failure is only the page flash — it never enters tracing.

### 10. Tear down

```powershell
docker compose -f docker-compose.observability.yml down
```

Add `-v` only when you want to wipe history.

---

## Related

- [security.md § Observability](security.md#observability) — production recipe
- [plugins-catalog.md](plugins-catalog.md) — Sentry plugin
- Framework: `tracing.md`; Sentry notes under logging
