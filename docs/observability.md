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
| `/readyz` | Ready when DB / queue / storage checks pass (no error details; the platform's **System check** shows them) |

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

## 排查手册

按顺序看，遇到现象就跳到对应小节。每一步都先确认上一步通过。

### 0. 启动前检查

```powershell
docker compose -f docker-compose.observability.yml ps
```

- 三个容器（jaeger、prometheus、grafana）都是 `running`。
- Grafana 端口以 Docker Desktop 里显示的映射为准（默认 `3300:3000`，`GRAFANA_PORT` 可改；若显示 `3000:3000`，访问 `http://127.0.0.1:3000`）。
- `.env` 里已配置 `OTEL_SERVICE_NAME`、`OTEL_EXPORTER_OTLP_ENDPOINT`、`OTEL_SDK_DISABLED=false`，并且 `METRICS_TOKEN` 与 `docker/observability/metrics_token` 内容一致。
- 修改 `.env` 后已重启 Go Web 进程（以及 `queue:work`）。

### 1. Jaeger 里没有 `laravel-go-admin` 服务

1. 确认 `OTEL_SDK_DISABLED=false`，且 `OTEL_EXPORTER_OTLP_ENDPOINT` 指向 `http://127.0.0.1:4318`（Go 在宿主机运行）或 `http://jaeger:4318`（Go 在 Compose 容器内运行）。
2. 必须发真实 HTTP 请求。`go test` 会强制关闭追踪，测试跑完 Jaeger 里不会有数据。
3. 刷新 Jaeger 页面，Service 下拉框可能需要几秒才出现新服务。

### 2. Prometheus 的 Targets 显示 DOWN

打开 `http://127.0.0.1:9090/targets`，看错误信息：

| 错误 | 原因 | 处理 |
|------|------|------|
| `401 Unauthorized` | token 不一致 | 对齐 `.env` 的 `METRICS_TOKEN` 与 `docker/observability/metrics_token` |
| `connection refused` | Go 服务没启动，或端口不是 8000 | 启动服务，确认监听端口 |

`host.docker.internal:8000` 对应宿主机运行的 Go，`app:8000` 对应 Compose 中的 Go 容器。两个目标只要有一个 UP 就不影响采集，另一个 DOWN 可以忽略。

### 3. Grafana 面板全是 No data

1. 先去 Prometheus（`http://127.0.0.1:9090`）直接查询 `http_requests_total`。查不到，说明问题在采集（回到第 2 节）。
2. 能查到，再检查 Grafana 面板的数据源是否指向 Prometheus，以及右上角时间范围是否包含数据时段。
3. 指标在 Go 进程内每 30 秒左右刷新一次，刚启动时需要等一会儿。

### 4. 用 Jaeger 找慢请求或报错

- **慢请求**：Service 选 `laravel-go-admin`，Min Duration 填 `200ms`，点 Find Traces，打开耗时最长的一条，看瀑布图里哪根横条最长。
- **报错**：Tags 填 `error=true`，带红色标记的就是出错的请求或任务。
- **按端或租户过滤**（开启多租户时）：`console=platform`、`tenant.code=<租户编码>`、`tenant.id=<id>`。
- **N+1 查询**：同一个 SQL 的 Span 在一次请求里重复出现很多次。

### 5. 队列任务失败

1. 确认 `queue:work` 进程在运行。没有它，任务不会执行，Jaeger 里也不会有任务的 span。
2. 在 Grafana 的 `Queue jobs` 面板看 `queue_jobs`（按 state 区分 pending、delayed、reserved）是否持续积压。再看 `queue_jobs_failed_total`（按队列统计永久失败的任务）和 `queue_failed_jobs`（`failed_jobs` 表当前行数）是否上升。
3. 在 Jaeger 里 Service 选 `laravel-go-admin`，Tags 填 `error=true`，找到任务对应的 span（红色标记）。租户任务带 `tenant.id`、`tenant.code`，可以按租户过滤。
4. 框架会为每次失败的队列任务以 `error` 级别写一条日志，包含 `attempt`（第几次尝试）。在应用日志里搜索对应时间的错误，看失败原因。

### 6. 从 Grafana 定位异常时段，再到 Jaeger

1. Grafana 打开 `Laravel Go Admin` 面板，右上角时间范围调到最近 1 小时，或者故障发生的时段。
2. 先看整体，面板名与 `docker/observability/grafana/dashboards/app.json` 一致：`HTTP request rate`（按 status 拆分，5xx 在这里看）、`HTTP requests by route`（哪个路由流量最大）、`Queue jobs`、`Tenants by status`。哪一项在某个时间点突变，就记下这个时间。
3. 点左侧 **Explore**，数据源切到 **Jaeger**，时间范围框选同一段，Service 选 `laravel-go-admin`，Tags 填 `error=true`。
4. 找到具体请求或任务后，按第 4 节（慢请求或报错）或第 5 节（队列任务）下钻。

### 7. 数据量太大或机器变卡

- 本地可以先 `docker compose -f docker-compose.observability.yml stop jaeger` 停掉 Jaeger，需要时再启动。
- 生产环境必须设置采样：`OTEL_TRACES_SAMPLER=parentbased_traceidratio`，`OTEL_TRACES_SAMPLER_ARG=0.1`。

### 8. 常用查询速查

| 目的 | 查询（Prometheus） |
|------|------|
| 请求速率 | `rate(http_requests_total[1m])` |
| 指标是否采集到 | `http_requests_total` |
| 队列积压 | `queue_jobs` |
| 队列永久失败（按队列） | `rate(queue_jobs_failed_total[5m])` |
| `failed_jobs` 表行数 | `queue_failed_jobs` |
| 租户数量（按 status） | `tenants` |

### 9. 邮件发送排查

后台配置的邮箱（租户自定义 SMTP、平台 SMTP 账号）和 `MAIL_MAILER` 都会产生追踪数据，但表现不同：

| 发送来源 | `mail.send` span | `mail sent` 日志 | HTTP 子 span |
|------|------|------|------|
| 租户自定义 SMTP（`mailer=workspace`） | 有 | 有 | 无（SMTP 直连 TCP） |
| 平台后台 SMTP 账号（`mailer=platform`） | 有 | 有 | 无 |
| 回退到 `MAIL_MAILER`（如 `resend`、`ses`） | 有，嵌套在外层 span 下 | 每层各一条 | Resend/SES 有 |
| 后台「发送测试邮件」按钮 | 无 | 无 | 无（直接调用传输层） |

1. **先确认日志级别。** `mail sent` 是 `debug` 级别，`.env` 默认 `LOG_LEVEL=info` 看不到。排查时临时改成 `LOG_LEVEL=debug`，用完改回。
2. **在 Jaeger 里找邮件。** Operation 搜 `mail.send`，Tags 填 `mail.mailer=workspace` 或 `mail.mailer=platform`。用 `mail.message.id` 可以把 span 和日志对应起来。
3. **看不到是哪台 SMTP 服务器。** span 和日志只记录 `workspace` 或 `platform`，不记录主机名。服务器失败的原因要查数据库里的 `last_error`，或者应用错误日志里的 `laravel.Report` 记录。
4. **测试邮件不在追踪里。** 「发送测试邮件」直接调用传输层，不经过框架的邮件管道，所以没有 `mail.send` span。要验证它是否成功，看页面上的提示即可。

### 10. 收尾

排查完后：

```powershell
docker compose -f docker-compose.observability.yml down
```

只有删除数据卷时才加 `-v`，它会清空 Prometheus 和 Grafana 的历史数据。

## Related

- [security.md § Observability](security.md#observability) — short production recipe
- [plugins-catalog.md](plugins-catalog.md) — Sentry plugin
- Framework docs: `tracing.md`, logging Sentry section
