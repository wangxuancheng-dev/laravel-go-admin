# 部署

交付编译好的二进制、前端资源和进程环境即可。视图与迁移已**嵌入**——服务器上不需要 `resources/`。

默认安装是**单控制台**（多租户关闭）。只有需要平台 + 工作区主机时再打开多租户，见 [tenancy.md](tenancy.md)。

## 要带上什么

| 路径 | 作用 |
|------|------|
| 二进制（`laravel-go-admin` 或自定名） | HTTP 服务与 CLI（`migrate`、`queue:work` …） |
| `.env`（或进程环境变量） | 配置；跨次部署保持 `APP_KEY` 稳定 |
| `public/`（含 `public/build/`） | Vite 生产资源（`npm run build`） |
| 可写 `storage/` | 日志、本地盘、若用则含 SQLite |

可选：用共享对象存储充当 `FILES_DISK` / `PUBLIC_FILES_DISK` / `TENANT_BACKUP_DISK`，替代单机本地盘。细节：[security.md § 二进制部署](security.md#二进制部署)。

## 构建

```powershell
$env:GOTOOLCHAIN = "go1.27.5"
$env:CGO_ENABLED = "0"
go build -o laravel-go-admin .
npm ci
npm run build
```

Docker 镜像（二进制 + `public/`）：`docker compose up --build`，或构建根目录 [`Dockerfile`](../../Dockerfile)。Compose 已单独跑 `queue` 服务。

## 环境变量

对外暴露前至少：

```ini
APP_ENV=production
APP_DEBUG=false
APP_KEY=base64:…          # 足够强；勿随意轮换
APP_URL=https://example.com
CACHE_STORE=database      # 或 redis — 生产勿用 memory/file/array
SESSION_DRIVER=database   # 或 redis
SERVER_HOST=0.0.0.0       # 不只监听本机、且不经本机反代时需要
SERVER_PORT=8000
TRUSTED_PROXIES=10.0.0.0/8   # 代理网段；见 .env.example
PASSWORD_BREACH_CHECK=hibp
DATABASE_URL=postgres://… # 或 mysql:// / mariadb:// — 生产尽量不用 SQLite
```

生产启动（`prodguard`）会拒绝 `APP_DEBUG=true`、空 `APP_KEY`、file/array 缓存或会话驱动，以及不完整的多租户主机配置。更多见 [security.md](security.md)。

开启多租户时还要设 `TENANCY_ENABLED`、`PLATFORM_HOST`、`TENANCY_BASE_DOMAIN`，并用共享缓存，使各进程看到同一套 host→租户映射。

## 进程

用同一二进制跑三个常驻进程（命令不同）：

| 进程 | 命令 | 说明 |
|---------|---------|-------|
| Web | `./laravel-go-admin` | 提供 HTTP；按需设 `SERVER_HOST` / `SERVER_PORT` |
| 队列 | `./laravel-go-admin queue:work --queue=slow,default` | `QUEUE_CONNECTION=sync` 时可省略（任务在请求内跑） |
| 调度 | `./laravel-go-admin schedule:run` | 一个 runner 即可；任务带 `OnOneRunner()` |

改动任务代码后的部署：`./laravel-go-admin queue:restart`。切换流量前或随切换执行：`./laravel-go-admin migrate`（仅在有意时再 seed）。

多机注意（共享缓存、会话、磁盘）：[tenancy.md § 生产说明](tenancy.md#生产说明)——其中多数条目在关闭多租户时同样适用。

## 反向代理

在 nginx / Caddy / ALB 终止 TLS，再反代到 Go 进程。将 `APP_URL` 设为对外 HTTPS 源，`TRUSTED_PROXIES` 设为代理网段，这样 `r.IP()`、Secure Cookie、白名单与限流才能看到真实客户端。

- 除非控制台必须共享 Cookie，否则保持 `SESSION_DOMAIN` 为空。
- 租户自定义域名与按需 TLS：[tenancy.md § 自定义域名与自动 HTTPS](tenancy.md#自定义域名与自动-https)（`/internal/tls/ask` 不得对公网开放）。

## 检查清单

- [ ] `APP_ENV=production`、`APP_DEBUG=false`、强 `APP_KEY`、HTTPS `APP_URL`
- [ ] 共享 `CACHE_STORE` 与 `SESSION_DRIVER`（`database` 或 `redis`）
- [ ] `PASSWORD_BREACH_CHECK=hibp`
- [ ] 二进制 + `.env` + `public/build/` + 可写 `storage/`
- [ ] 需要时 `SERVER_HOST=0.0.0.0`；反代后设 `TRUSTED_PROXIES`
- [ ] 分开跑 Web、`queue:work`、`schedule:run`
- [ ] 生产数据用 Postgres 或 MySQL/MariaDB（SQLite 仅适合单机试用）
- [ ] 可选：`SENTRY_DSN`；带采样的 `OTEL_*` + `METRICS_TOKEN` — [observability.md](observability.md)
- [ ] 可选实时：在确有 live 需求前保持 `BROADCAST_CONNECTION=log` — [realtime.md](realtime.md)

## 相关文档

- [security.md](security.md) — 响应头、白名单、二进制布局
- [tenancy.md](tenancy.md) — 多主机与多机
- [observability.md](observability.md) — 生产追踪与指标
- [getting-started.md](getting-started.md) — 本地安装
