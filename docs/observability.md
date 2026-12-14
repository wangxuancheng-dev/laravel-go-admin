# Observability

Errors (`SENTRY_DSN`), traces (`OTEL_*`), and Prometheus metrics (`/metrics`)
are env-only. Leave them empty until a collector exists; an empty OTLP endpoint
records no spans.

This guide: **新手上手** (how to read the UIs) → **Local stack** (env + Compose) →
**Production** → **排查手册** (when something is empty or wrong). Framework span
names and sampling: installed `tracing.md`. There is **no video** in this repo.

| Signal | Config | Local UI | Production |
|--------|--------|----------|------------|
| Traces | `OTEL_EXPORTER_OTLP_ENDPOINT` | Jaeger `http://127.0.0.1:16686`；Grafana → Explore → Jaeger | Jaeger / Tempo / Sentry OTLP |
| Metrics | App `/metrics` | Grafana Dashboards → **Laravel Go Admin**（`admin`/`admin`） | Prometheus scrape + Grafana；`METRICS_TOKEN` |
| Errors | `SENTRY_DSN` | Sentry cloud / self-hosted | Same；与 traces 分开 |

Console **Dashboard** pages are product UI, not an APM board.

Grafana 端口：Compose 默认宿主机 **`3300`**（`GRAFANA_PORT` 可改）。若 Docker 映射是
`3000:3000`，则打开 `http://127.0.0.1:3000`。以
`docker compose -f docker-compose.observability.yml ps` 为准。

---

## 新手上手

目标：先看到链路和曲线，再学会「看板异常 → 下钻一条 trace」。

### 看什么去哪

| 我想看… | 去哪 | 怎么找 |
|---------|------|--------|
| 某次请求慢在哪一步 | Explore → **Jaeger**，或 http://127.0.0.1:16686 | Service `laravel-go-admin`；Min Duration 可填 `200ms` |
| 某次 5xx / 任务失败的瀑布图 | 同上 | Tags `error=true`，点开红色那条 |
| HTTP QPS、哪些路由最忙、有没有 5xx | Dashboards → **Laravel Go Admin** | 见下方 [读看板](#读看板) |
| 队列是否积压 | 同一看板 `Queue jobs` | `pending` / `reserved` 是否持续升高 |
| 哪个队列永久失败了多少次 | Explore → **Prometheus** | `rate(queue_jobs_failed_total[5m])`（按 `queue` 分线） |
| 失败任务清单（名、队列、错误原文） | 控制台 **Failed jobs** | 比看板更适合定位「哪一个」 |
| 邮件有没有发出、卡在哪 | Explore → **Jaeger** | Operation 搜 `mail.send`；细节见 [邮件发送排查](#9-邮件发送排查) |

**易混：** 看板 **Queue jobs ≠ 队列失败**（只反映积压）。失败用
`queue_jobs_failed_total`、错误 span 或 Failed jobs 页。

Grafana 界面可改中文：头像 → Profile → Preferences → Language → 中文（简体）。
**面板标题**写在看板 JSON 里，不会自动翻译。

### 五分钟跑通

1. **起采集栈**（可与主 Compose 并存）：

   ```powershell
   docker compose -f docker-compose.observability.yml up -d
   docker compose -f docker-compose.observability.yml ps
   ```

2. **应用导出**（宿主机 `laravel dev` / `serve`）：`.env` 里设
   `OTEL_SERVICE_NAME=laravel-go-admin`、
   `OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318`、
   `OTEL_SDK_DISABLED=false`，以及与 `docker/observability/metrics_token` 一致的
   `METRICS_TOKEN`。改完重启 Web；保持 `queue:work` 在跑（`laravel dev` 已带）。
   完整说明：[Local stack](#local-stack)。

3. **真实流量**：登录控制台，点几个列表页。不要只跑 `go test`（测试会关掉追踪）。

4. **看链路**：Explore → Jaeger → Service `laravel-go-admin` → Run query。点开一条：
   根 span 是 HTTP，下面常有 DB / cache 子 span。

5. **看曲线**：Dashboards → Laravel Go Admin，时间选 Last 15 minutes。全是 No data
   时先看 http://127.0.0.1:9090/targets ：`host.docker.internal:8000` 应为 UP
   （`app:8000` DOWN 可忽略），再等约 30 秒。

日常习惯：**曲线突变 → 记下时间 → Explore/Jaeger 用同一时间范围下钻**。

### 读看板

看板 `Laravel Go Admin`（`docker/observability/grafana/dashboards/app.json`）四个面板：

| 面板 | 看什么 | 怎么读 |
|------|--------|--------|
| **HTTP request rate** | 每秒请求数，按 HTTP status | `5xx` 突起 = 服务端出错时段；`404` 多 = 路由/链接问题 |
| **HTTP requests by route** | 最热的 method + 路由 | 找「谁把流量打满」；和慢 trace 对照路由名 |
| **Queue jobs** | 各队列 `pending` / `delayed` / `reserved` | 积压；**不是**失败次数 |
| **Tenants by status** | 租户数量（开了多租户才有意义） | 例如 `ready` 是否突然变少 |

时间范围先用 Last 15 minutes / 1 hour；刷新可开 10s。数值很小（如 0.04 req/s）
时曲线仍算「有数据」，不是 No data。

### 找慢请求与报错

**从曲线到一条请求（推荐）：**

1. 看板里看到某时刻 5xx 升高或某路由突增，记住时间。
2. Explore → **Jaeger**，时间范围对齐该时段，Service `laravel-go-admin`。
3. 报错：Tags `error=true`。慢请求：在 Jaeger UI 填 Min Duration `200ms`，或在
   结果里按 Duration 排序，打开最长的一条。
4. 瀑布图里**横条最长**的子 span 就是主要耗时（常见：慢 SQL、出站 HTTP、邮件）。

**多租户过滤（可选）：** Tags 可用 `console=platform`、`tenant.code=…`、
`tenant.id=…`。

**N+1：** 同一次请求里，同一个 SQL 的 span 重复很多次。

**队列失败（认队列 / 认任务）：**

| 你要知道 | 看 |
|----------|-----|
| 哪个队列 | span 标签 `messaging.destination.name`，或 PromQL 的 `queue` |
| 哪个任务 | span Operation（如 `app/jobs.DeliverWebhook`），或 Failed jobs 的 Name |
| 错误原文 | Failed jobs 页，或应用 error 日志里的 `attempt` |

更深步骤：[队列任务失败](#5-队列任务失败)。

自定义 span：`tracing.Start(ctx, …)`（把 request / command / job 的 ctx 往下传）。
多租户时 HTTP/任务 span 带 `console`；租户侧还有 `tenant.id` / `tenant.code`。
指标故意不加 per-tenant 标签（控制基数）。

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
| OTLP HTTP | `127.0.0.1:4318`（framework 会拼 `/v1/traces`） |
| Prometheus | http://127.0.0.1:9090 |
| Grafana | 默认 http://127.0.0.1:3300（`admin`/`admin`；`GRAFANA_PORT` / 映射以 `ps` 为准） |

Stop: `docker compose -f docker-compose.observability.yml down`。加 `-v` 会清空
Prometheus/Grafana 卷。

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

Then follow [新手上手](#新手上手).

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
  `OTEL_EXPORTER_OTLP_TRACES_HEADERS`（见 `tracing.md`），issues 用 `SENTRY_DSN`。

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
| `/readyz` | Ready when DB / queue / storage checks pass（细节在平台 System check） |

Outside console auth and IP allowlists. See `.env.example`.

### Sizing

Defaults target a **minimal 2C4G** host (web + `queue:work` + scheduler; Postgres
and Redis external):

| Host | Stack | Notes |
|------|-------|-------|
| **2C4G** | Prometheus/Grafana `512m`，Alertmanager `128m`；Jaeger 可选 | `retention.time=7d`；不查链路可停 jaeger；采样 `0.05`–`0.1`；建议 1–2G swap |
| **4C8G** | 四件套 | Prometheus `1g`，`retention.time=15d`，采样 `0.1` |
| **8C16G+** | 独立监控机或托管 | 监控与业务分离；前置 OTel Collector |

### Checklist

- [ ] Collector reachable from every web and queue process
- [ ] `OTEL_TRACES_SAMPLER` set for production load
- [ ] `METRICS_TOKEN` set; scrape only from trusted network
- [ ] Grafana/Sentry access controlled; local `admin`/`admin` never reused
- [ ] Separate processes: web, `queue:work`, `schedule:run`（见 [tenancy production notes](tenancy.md#production-notes)）

---

## 排查手册

按现象跳转；每步先确认上一步已通过。日常读数见 [新手上手](#新手上手)。

### 0. 启动前检查

```powershell
docker compose -f docker-compose.observability.yml ps
```

- jaeger、prometheus、grafana 均为 `running`。
- Grafana 端口以映射为准（默认 `3300:3000`；若是 `3000:3000` 则访问 `:3000`）。
- `.env`：`OTEL_SERVICE_NAME`、`OTEL_EXPORTER_OTLP_ENDPOINT`、`OTEL_SDK_DISABLED=false`；
  `METRICS_TOKEN` 与 `docker/observability/metrics_token` 一致。
- 改 `.env` 后已重启 Web 与 `queue:work`。

### 1. Jaeger 里没有 `laravel-go-admin`

1. `OTEL_SDK_DISABLED=false`；endpoint 为 `http://127.0.0.1:4318`（宿主机）或
   `http://jaeger:4318`（Compose 内）。
2. 必须有真实 HTTP；`go test` 不会导出。
3. 刷新页面，Service 下拉可能延迟几秒。

### 2. Prometheus Targets 为 DOWN

打开 http://127.0.0.1:9090/targets ：

| 错误 | 原因 | 处理 |
|------|------|------|
| `401 Unauthorized` | token 不一致 | 对齐 `.env` 与 `docker/observability/metrics_token` |
| `connection refused` | Go 未起或端口不是 8000 | 启动服务并核对端口 |

`host.docker.internal:8000` = 宿主机 Go；`app:8000` = Compose 内 Go。有一个 UP 即可。

### 3. Grafana 面板 No data

1. Prometheus 查 `http_requests_total`。没有 → 回到第 2 节。
2. 有数据 → 确认看板数据源是 Prometheus，时间范围盖住采集时段。
3. 指标约 30s 刷新一次；刚启动请稍等。
4. `Queue jobs` 全为 0 时可能几乎看不见线，仍算有序列；失败请另查
   `queue_jobs_failed_total`。

### 4. 慢请求 / 报错找不到

先按 [找慢请求与报错](#找慢请求与报错)。仍没有：确认该时段确有流量、时间范围对齐、
Tags 未写错（`error=true` 无空格）。

### 5. 队列任务失败

| 现象 | 入口 | 含义 |
|------|------|------|
| 积压 | 看板 `Queue jobs` → `queue_jobs` | 还在等或正在跑 |
| 永久失败 | `queue_jobs_failed_total`、`queue_failed_jobs`、Failed jobs 页 | 重试耗尽写入 `failed_jobs` |

1. 确认 `queue:work` 在跑，否则没有任务 span。
2. 失败按队列：Explore → Prometheus → `rate(queue_jobs_failed_total[5m])`。
3. 单次失败：Explore → Jaeger → `error=true`；看 Operation、
   `messaging.destination.name`、租户 Tags。
4. 清单与原文：控制台 Failed jobs；日志里搜对应时间的 error（含 `attempt`）。

### 6. 从看板到 Jaeger（复习）

1. 看板框住异常时段。
2. Explore → Jaeger，同一时间，Service `laravel-go-admin`，需要时 Tags `error=true`。
3. 下钻后对照第 4 / 5 节。

### 7. 机器卡或数据太多

- 本地：`docker compose -f docker-compose.observability.yml stop jaeger`，需要再起。
- 生产：必须采样，`OTEL_TRACES_SAMPLER=parentbased_traceidratio`，
  `OTEL_TRACES_SAMPLER_ARG=0.1`。

### 8. 常用 Prometheus 查询

Explore → **Prometheus**（或 http://127.0.0.1:9090 → Graph）：

| 目的 | 查询 |
|------|------|
| 请求速率（按状态） | `sum by (status) (rate(http_requests_total[1m]))` |
| 是否采到指标 | `http_requests_total` |
| 队列积压 | `queue_jobs` |
| 永久失败（按队列） | `rate(queue_jobs_failed_total[5m])` |
| 只看 default 队列失败 | `rate(queue_jobs_failed_total{queue="default"}[5m])` |
| 失败表行数 | `queue_failed_jobs` |
| 租户数 | `tenants` |

### 9. 邮件发送排查

| 发送来源 | `mail.send` span | `mail sent` 日志 | HTTP 子 span |
|----------|------------------|------------------|--------------|
| 租户自定义 SMTP（`mailer=workspace`） | 有 | 有 | 无（SMTP TCP） |
| 平台 SMTP 账号（`mailer=platform`） | 有 | 有 | 无 |
| 回退 `MAIL_MAILER`（resend / ses 等） | 有（可嵌套） | 每层各一条 | 常有 |
| 后台「发送测试邮件」 | 无 | 无 | 无（直连传输层） |

1. `mail sent` 是 **debug** 日志；默认 `LOG_LEVEL=info` 看不到，排查时临时改
   `debug`。
2. Jaeger：Operation `mail.send`；Tags `mail.mailer=workspace|platform`；用
   `mail.message.id` 对照日志。
3. span/日志不暴露 SMTP 主机名；失败看库里的 `last_error` 或 `laravel.Report`。
4. 「测试邮件」成功与否只看页面提示，不进追踪。

### 10. 收尾

```powershell
docker compose -f docker-compose.observability.yml down
```

只有要清空历史时才加 `-v`。

---

## Related

- [security.md § Observability](security.md#observability) — production recipe
- [plugins-catalog.md](plugins-catalog.md) — Sentry plugin
- Framework: `tracing.md`；logging 中的 Sentry 小节
