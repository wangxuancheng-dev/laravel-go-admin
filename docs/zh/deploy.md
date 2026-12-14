# 部署

交付编译好的二进制（或容器镜像）、前端资源与进程环境即可。视图与迁移已**嵌入**——服务器上不需要 `resources/`。

默认安装是**单控制台**（多租户关闭）。只有需要平台 + 工作区主机时再打开多租户，见 [tenancy.md](tenancy.md)。

任选下方一种方式。环境变量与检查清单共用。

| 方式 | 适合 | 本仓库 |
|--------|-----------|--------------|
| [二进制](#二进制) | 虚拟机 / 裸机，systemd + 反向代理 | `go build` + `npm run build` |
| [Docker Compose](#docker-compose) | 单机，应用旁挂 Postgres + Redis | [`Dockerfile`](../../Dockerfile)、[`docker-compose.yml`](../../docker-compose.yml) |
| [Kubernetes](#kubernetes) | 多节点、自有集群 / Helm | 原则 + [最小清单](../deploy/k8s/)（不是完整 Chart） |

## 每种部署都需要

| 部分 | 作用 |
|-------|------|
| 应用二进制 / 镜像 | HTTP 服务与 CLI（`migrate`、`queue:work`、`schedule:work` …） |
| 配置 | `.env` 或进程 / Secret 环境变量；跨次部署保持 `APP_KEY` 稳定 |
| `public/build/` | Vite 资源（`npm run build`）；已打进 Docker 镜像 |
| 可写 `storage/` 或对象存储 | 本地盘、日志；水平扩展后优先用 S3 类磁盘 |

### 环境变量

```ini
APP_ENV=production
APP_DEBUG=false
APP_KEY=base64:…          # 足够强；勿随意轮换
APP_URL=https://example.com
CACHE_STORE=database      # 或 redis — 生产勿用 memory/file/array
SESSION_DRIVER=database   # 或 redis
SERVER_HOST=0.0.0.0
SERVER_PORT=8000
TRUSTED_PROXIES=10.0.0.0/8   # 代理网段；见 .env.example
PASSWORD_BREACH_CHECK=hibp
DATABASE_URL=postgres://… # 或 mysql:// / mariadb://
```

生产启动（`prodguard`）会拒绝 `APP_DEBUG=true`、空 `APP_KEY`、file/array 缓存或会话驱动，以及不完整的多租户主机配置。更多见 [security.md](security.md)。

开启多租户时还要设 `TENANCY_ENABLED`、`PLATFORM_HOST`、`TENANCY_BASE_DOMAIN`，并用**共享**缓存，使各副本看到同一套 host→租户映射。

### 进程

同一二进制（或镜像），三种角色：

| 角色 | 命令 | 说明 |
|------|---------|-------|
| Web | `./laravel-go-admin` | 提供 HTTP |
| 队列 | `./laravel-go-admin queue:work --queue=slow,default` | `QUEUE_CONNECTION=sync` 时可省略 |
| 调度 | `./laravel-go-admin schedule:work` | 常驻，每分钟跑到期任务。一次性替代：cron `* * * * * … schedule:run` |

改动任务代码后的部署：`queue:restart`。切换流量时执行 `migrate`（仅在有意时再 seed）。

多机共享缓存 / 会话 / 磁盘：[tenancy.md § 生产说明](tenancy.md#生产说明)（关闭多租户时同样适用）。

### 反向代理

在 nginx / Caddy / ALB / Ingress 终止 TLS。将 `APP_URL` 设为对外 HTTPS 源，`TRUSTED_PROXIES` 设为代理网段，这样 `r.IP()`、Secure Cookie、白名单与限流才能看到真实客户端。

- 除非控制台必须共享 Cookie，否则保持 `SESSION_DOMAIN` 为空。
- 租户自定义域名与按需 TLS：[tenancy.md § 自定义域名与自动 HTTPS](tenancy.md#自定义域名与自动-https)（`/internal/tls/ask` 不得对公网开放）。
- 探针：`/healthz`（存活）、`/readyz`（就绪）、`/up`。

### 检查清单

- [ ] `APP_ENV=production`、`APP_DEBUG=false`、强 `APP_KEY`、HTTPS `APP_URL`
- [ ] 共享 `CACHE_STORE` 与 `SESSION_DRIVER`（`database` 或 `redis`）
- [ ] `PASSWORD_BREACH_CHECK=hibp`
- [ ] 前端资源就位（`public/build/` 或已包含它们的镜像）
- [ ] 反代后设 `TRUSTED_PROXIES`；进程需绑全部网卡时设 `SERVER_HOST=0.0.0.0`
- [ ] 分开跑 Web、队列 worker、调度器
- [ ] 生产数据用 Postgres 或 MySQL/MariaDB
- [ ] 可选：`SENTRY_DSN`；带采样的 `OTEL_*` + `METRICS_TOKEN` — [observability.md](observability.md)
- [ ] 可选实时：在确有需求前保持 `BROADCAST_CONNECTION=log` — [realtime.md](realtime.md)

---

## 二进制

在 CI 或构建机编译，把产物拷到服务器。

```powershell
$env:GOTOOLCHAIN = "go1.27.5"
$env:CGO_ENABLED = "0"
go build -o laravel-go-admin .
npm ci
npm run build
```

服务器上放置：

- `laravel-go-admin`
- `.env`
- `public/`（含 `public/build/`）
- 可写 `storage/`

布局细节：[security.md § 二进制部署](security.md#二进制部署)。

### systemd（示意）

三个 unit，相同 `WorkingDirectory` 与 `EnvironmentFile`：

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

前面用 nginx/Caddy；若代理终止 TLS，勿把 Go 端口直接暴露公网。

---

## Docker Compose

根目录 [`Dockerfile`](../../Dockerfile) 编译静态 Go 二进制并复制 `public/`（含 Vite 产物）。[`docker-compose.yml`](../../docker-compose.yml) 包含：

| 服务 | 角色 |
|---------|------|
| `app` | Web（镜像默认 `CMD`），`/readyz` 健康检查，`app_storage` 卷 |
| `queue` | `queue:work --queue=slow,default` |
| `scheduler` | `schedule:work` |
| `postgres` / `redis` | 本地依赖（真实部署可改用托管 DB/Redis） |

```powershell
docker compose up --build -d
docker compose exec app /app/laravel-go-admin migrate
```

Compose 会注入 `CACHE_STORE` / `QUEUE_CONNECTION` / `SESSION_DRIVER=redis`，并把 `DATABASE_URL` 指到 `postgres` 服务。用 `.env` / `env_file` 合并密钥；前面有主机反代时设置生产用的 `APP_URL`、`APP_KEY`、`TRUSTED_PROXIES`。

说明：

- 单机共享 `app_storage` 卷适合试用。多个 app 副本时把文件迁到 S3 类磁盘（见多租户生产说明）。
- 镜像默认 `APP_ENV=production`、`SERVER_HOST=0.0.0.0`。
- 可观测栈另起：`docker compose -f docker-compose.observability.yml up -d` — [observability.md](observability.md)。

---

## Kubernetes

仓库**不**附带 Helm Chart。把应用看成**同一镜像**的 **三个 Deployment**（或一个 Web + 两个 worker），`command` 不同：

| 工作负载 | `command` |
|----------|-----------|
| web | `["/app/laravel-go-admin"]` |
| queue | `["/app/laravel-go-admin", "queue:work", "--queue=slow,default"]` |
| scheduler | `["/app/laravel-go-admin", "schedule:work"]` — **replicas: 1**（任务有 `OnOneRunner()`，一个 Pod 即可） |

共同要求：

- **Secret / ConfigMap** 承载与[环境变量](#环境变量)相同的配置（`APP_KEY`、`DATABASE_URL`、`REDIS_URL`、`TRUSTED_PROXIES` …）。
- **外部** Postgres 与 Redis（或 Operator）；不要依赖仅 Compose 可用的服务 DNS。
- **文件**：仅单 Web 副本时可用 PVC；否则用对象存储作 `FILES_DISK` / `PUBLIC_FILES_DISK` / `TENANT_BACKUP_DISK`。
- Web Pod **探针**：存活 `GET /healthz`，就绪 `GET /readyz`。
- **Service + Ingress**（或 Gateway）终止 TLS；设置 `APP_URL` 与指向 Ingress/网段的 `TRUSTED_PROXIES`。
- 发布：切流量前用 Job 或 init 跑 `migrate`；worker 仍跑旧代码时再 `queue:restart`。

最小起步清单（改镜像、密钥、主机）：[`docs/deploy/k8s/`](../deploy/k8s/)。仅为示例，不是受支持的生产 Chart。

```powershell
# 编辑 image 与 secret 之后
kubectl apply -f docs/deploy/k8s/
```

---

## 相关文档

- [security.md](security.md) — 响应头、白名单、二进制布局
- [tenancy.md](tenancy.md) — 多主机与多机
- [observability.md](observability.md) — 生产追踪与指标
- [getting-started.md](getting-started.md) — 本地安装
