# Observability

Errors (`SENTRY_DSN`), traces (`OTEL_*`), and Prometheus metrics (`/metrics`)
are env-only. Leave them empty until a collector exists; an empty OTLP endpoint
records no spans.

This guide covers a **local stack that mirrors production shape** (OTLP collector
UI + Prometheus + Grafana), then the production checklist. Framework detail for
span names and sampling lives in the installed `tracing.md`.

## What each piece is for

| Signal | Config | Local UI | Production |
|--------|--------|----------|------------|
| Traces | `OTEL_EXPORTER_OTLP_ENDPOINT` | Jaeger `http://127.0.0.1:16686` (also Grafana → Explore → Jaeger) | Jaeger / Grafana Tempo / Sentry OTLP |
| Metrics | App serves `/metrics` | Grafana `http://127.0.0.1:3300` (admin/admin) | Prometheus scrape + Grafana; protect with `METRICS_TOKEN` |
| Errors | `SENTRY_DSN` | — (Sentry cloud or self-hosted) | Same; separate from traces |

Console **Dashboard** pages are product UI, not an APM board.

## Local stack

Compose file: [`docker-compose.observability.yml`](../docker-compose.observability.yml).
It does **not** replace [`docker-compose.yml`](../docker-compose.yml); start it
beside a host binary or merge it with the main stack.

### 1. Start collectors

```powershell
docker compose -f docker-compose.observability.yml up -d
```

| Service | Port |
|---------|------|
| Jaeger UI | http://127.0.0.1:16686 |
| OTLP HTTP | `127.0.0.1:4318` (framework appends `/v1/traces`) |
| Prometheus | http://127.0.0.1:9090 |
| Grafana | http://127.0.0.1:3300 (user `admin` / password `admin`; override port with `GRAFANA_PORT`, credentials with `GF_SECURITY_ADMIN_USER` / `GF_SECURITY_ADMIN_PASSWORD`) |

Stop with `docker compose -f docker-compose.observability.yml down`.
Add `-v` only if you want to wipe Prometheus/Grafana volumes.

### 2. Point the app at them

In `.env` (host binary or IDE run on port 8000):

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

Restart the web process (and `queue:work` if you want job spans). Feature tests
force `OTEL_SDK_DISABLED=true`; they will not export.

Prometheus scrapes `host.docker.internal:8000/metrics` (host app) and
`app:8000/metrics` (Compose app). Whichever is up wins; the other target stays
down without breaking scrapes. Keep `docker/observability/metrics_token` in sync
with `METRICS_TOKEN` (or leave both empty and disable scrape auth).

### 3. Optional: main Compose + observability together

```powershell
docker compose -f docker-compose.yml -f docker-compose.observability.yml up -d --build
```

Give the app/queue containers the same OTEL settings via `.env`, but use the
Docker DNS name so traffic stays on the compose network:

```ini
OTEL_EXPORTER_OTLP_ENDPOINT=http://jaeger:4318
OTEL_SERVICE_NAME=laravel-go-admin
```

### 4. Exercise and read

1. Hit a few console pages or APIs that query the DB (login, list views).
2. **Traces:** Jaeger → Search → Service `laravel-go-admin` → Find Traces. Open
   one request: expect the HTTP root span with child DB / cache / outgoing HTTP
   spans. Or Grafana → Explore → Jaeger.
3. **Metrics:** Grafana → Dashboards → Laravel Go Admin (provisioned). Or
   Prometheus → Graph → `rate(http_requests_total[1m])`.
4. **Failed spans (optional):** trigger one real 5xx, failed command, or failed
   job, then look for the red/error span; revert afterward. No need to leave
   intentional sleeps or broken handlers in the tree.

Custom app spans: `tracing.Start(ctx, …)` from the framework (pass the request /
command / job context down so children nest).

With tenancy on, HTTP and job spans get `console=platform|tenant`. Tenant-host
and tenant-job spans also set `tenant.id` / `tenant.code`. Platform handlers that
`Enter` a workspace keep `console=platform` and only add the tenant refs, so you
can still tell platform traffic from tenant-host traffic. `EachTenant` opens a
child span per workspace instead of overwriting one parent. Metrics stay without
per-tenant labels on purpose (cardinality).

## Production reference

Same topology as local: app exports OTLP → collector; Prometheus scrapes
`/metrics`; Grafana (or Sentry) for people. Differences are auth, sampling, and
network exposure.

### Traces

```ini
OTEL_SERVICE_NAME=laravel-go-admin
OTEL_EXPORTER_OTLP_ENDPOINT=https://otel.example.com:4318
OTEL_TRACES_SAMPLER=parentbased_traceidratio
OTEL_TRACES_SAMPLER_ARG=0.1
```

- Sample in production (~10% above). Full volume only in staging when debugging.
- Prefer a collector (Grafana Alloy / OpenTelemetry Collector) in front of
  Tempo/Jaeger rather than shipping every app replica straight to a SaaS URL when
  you need buffering and tail sampling.
- Sentry traces: set `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` +
  `OTEL_EXPORTER_OTLP_TRACES_HEADERS` (framework `tracing.md`), and `SENTRY_DSN`
  for issues — two pipelines.

### Metrics

```ini
METRICS_TOKEN=long-random-secret
```

Scrapers must send `Authorization: Bearer <token>`. Do not publish `/metrics` on
the public internet without the token (or scrape only on a private network /
sidecar). Example Prometheus job:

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

Series the app exposes: `http_requests_total`, `queue_jobs`, `tenants` (when
tenancy is on). Gauges refresh about every 30s in the server process.

### Health (orchestrators, not APM)

| Path | Role |
|------|------|
| `/up`, `/healthz` | Liveness |
| `/readyz` | Ready when DB / queue / storage checks pass |

These sit outside console auth and IP allowlists. See `.env.example`.

### Sizing

`docker-compose.observability.yml` defaults are sized for a **minimal 2C4G host**
(running web + `queue:work` + scheduler, with Postgres and Redis external):

| Host spec | Observability stack | Key adjustments |
|-----------|---------------------|-----------------|
| **2C4G (default)** | Prometheus (`512m`), Grafana (`512m`), Alertmanager (`128m`); Jaeger (`512m`) optional | Keep `retention.time=7d`; skip `jaeger` unless debugging (`up -d prometheus alertmanager grafana`), or sample at `0.05`–`0.1`; enable 1–2 GB swap |
| **4C8G** | All four services | Raise Prometheus `mem_limit` to `1g` and `retention.time=15d`; sample traces at `0.1` |
| **8C16G+ / multi-node** | Separate monitoring host or managed SaaS | Move Prometheus/Grafana/Tempo/Jaeger off app nodes; put an OTel Collector in front for buffering and tail sampling |

### Checklist

- [ ] Collector reachable from every web and queue process
- [ ] `OTEL_TRACES_SAMPLER` set for production load
- [ ] `METRICS_TOKEN` set; scrape only from trusted network
- [ ] Grafana/Sentry access controlled; local `admin`/`admin` never reused
- [ ] Separate processes still apply: web, `queue:work`, `schedule:run` (see [tenancy production notes](tenancy.md#production-notes))

## Related

- [security.md § Observability](security.md#observability) — short production recipe
- [plugins-catalog.md](plugins-catalog.md) — Sentry plugin
- Framework docs: `tracing.md`, logging Sentry section
