# 部署

交付编译好的二进制（或容器镜像）、前端资源与进程环境即可。视图与迁移已**嵌入**——服务器上不需要 `resources/`。

默认安装是**单控制台**（多租户关闭）。只有需要平台 + 工作区主机时再打开多租户，见 [tenancy.md](tenancy.md)。

任选下方一种方式。环境变量与检查清单共用。

| 方式 | 适合 | 本仓库 |
|--------|-----------|--------------|
| [二进制](#二进制) | 虚拟机 / 裸机，systemd + 反向代理 | `go build` + `npm run build` |
| [Docker Compose](#docker-compose) | 单机，应用旁挂 Postgres + Redis | [`Dockerfile`](../../Dockerfile)、[`docker-compose.yml`](../../docker-compose.yml) |
| [Kubernetes](#kubernetes) | 多节点、自有集群 / Helm | 原则 + [最小清单](../deploy/k8s/)（不是完整 Chart） |
| [Laravel Cloud](#laravel-cloud) | 托管平台 — 自己不用管 systemd / cron | 可选；跟框架与 Cloud 文档 |

## 每种部署都需要

| 部分 | 作用 |
|-------|------|
| 应用二进制 / 镜像 | HTTP 服务与 CLI（`migrate`、`queue:work`、`schedule:work` …） |
| 配置 | `.env` 或进程 / Secret 环境变量；跨次部署保持 `APP_KEY` 稳定 |
| `public/build/` | Vite 资源（`npm run build`）；已打进 Docker 镜像 |
| `bootstrap/ssr/` | 仅在开启[服务端渲染](#服务端渲染ssr)时需要 |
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
SERVER_BODY_TIMEOUT=120   # 请求体到达的空闲秒数；大文件上传可加大
TRUSTED_PROXIES=10.0.0.0/8   # 代理网段；见 .env.example
PASSWORD_BREACH_CHECK=hibp
DATABASE_URL=postgres://… # 或 mysql:// / mariadb://
```

生产启动（`prodguard`）会拒绝 `APP_DEBUG=true`、空 `APP_KEY`、file/array 缓存或会话驱动，以及不完整的多租户主机配置。更多见 [security.md](security.md)。

开启多租户时还要设 `TENANCY_ENABLED`、`PLATFORM_HOST`、`TENANCY_BASE_DOMAIN`，并用**共享**缓存，使各副本看到同一套 host→租户映射。

### 进程

同一二进制（或镜像），三种角色，另有一个可选的 Node 进程用于[服务端渲染](#服务端渲染ssr)——与框架 [deployment](https://laravel.com/go/docs/deployment) 一致（HTTP 旁再跑 `queue:work` 与调度器）：

| 角色 | 命令 | 说明 |
|------|---------|-------|
| Web | `./laravel-go-admin` | 提供 HTTP（默认监听 `127.0.0.1:8000`；容器内用 `SERVER_HOST=0.0.0.0`） |
| 队列 | `./laravel-go-admin queue:work --queue=fast,tenant,slow,default` | `QUEUE_CONNECTION=sync` 时可省略。可加副本扩容；租户定时较重时建议拆进程只听 `fast` 或 `tenant`。规模与 `TENANT_SCHEDULE_SHARDS` 见 [tenancy.md](tenancy.md#租户级定时moduleschedules)。 |
| 调度 | 见下 | 虚拟机上框架默认：**cron** 每分钟一次。无 cron 的容器：常驻 `schedule:work` |

**调度（服务器上的官方写法）：**

```cron
* * * * * cd /path/to/app && ./laravel-go-admin schedule:run >> /dev/null 2>&1
```

**调度（Compose / Kubernetes）：** 单独进程跑 `./laravel-go-admin schedule:work`（无需装 cron）。若使用亚分钟任务，部署后还可跑 `schedule:interrupt`，避免正在跑的 `schedule:run` 在本分钟内继续用旧二进制。

切换流量时（开发或可接受短暂停时的简易写法）：

```shell
./laravel-go-admin migrate --force   # 生产环境不加 --force 会交互确认
./laravel-go-admin queue:restart     # worker 跑完当前任务后退出，由监督进程拉起新二进制
```

生产上线后优先按[平滑升级](#平滑升级)做。仅在有意时再 seed。多机共享缓存 / 会话 / 磁盘：[tenancy.md § 生产说明](tenancy.md#生产说明)（关闭多租户时同样适用）。

### 服务端渲染（SSR）

可选。不开启时，标题、描述和站点地图照常可用，但正文要等浏览器运行 JavaScript 才出现，而部分蜘蛛（如百度）很少运行。有工作区允许搜索引擎收录访客页面时再开启。

1. 用 `npm run build:ssr` 代替 `npm run build`。它会另外生成 `bootstrap/ssr/`，运行需要 Node 22，不需要 `node_modules`。
2. 在 Web 进程旁运行同一次构建产出的 `node bootstrap/ssr/app.js`，每次部署都要重启它。
3. 设置 `INERTIA_SSR=true`；SSR 服务不在 `http://127.0.0.1:13714` 时再设 `INERTIA_SSR_URL`。

切勿对外开放 13714 端口：该服务没有鉴权，访问 `/shutdown` 就会停止它。默认只监听 `127.0.0.1`，除非**构建时**设置了 `SSR_HOST`（Docker 镜像为了内部网络这样做）。服务停止或超过 5 秒未响应时，页面照旧由浏览器渲染，并记录日志。

### 平滑升级

适用于[二进制](#二进制)、[Docker Compose](#docker-compose)、[Kubernetes](#kubernetes)（以及蓝绿/滚动）：Web、队列、调度共用同一二进制（或镜像）和同一套库时，可以接近无感发布。前提是**迁移尽量只增量**（加表/加列、给默认值）；删列、改名、改队列任务载荷要拆成两步发，或等旧进程都停掉再做。

推荐顺序（蓝绿或滚动均可）：

1. **起新版**（绿）：Web / 队列 / 调度用新二进制；旧版（蓝）可暂时并存。增量迁移下，新旧代码应都能跑在「尚未删列」的 schema 上。
2. **切流量**到新版，停旧版 Web；对队列发 `queue:restart`（或停旧 worker），等在跑任务结束再拉起新 worker。
3. **再迁库**  
   - 平台：`./laravel-go-admin migrate --force`  
   - 多租户：见下「只更新部分租户」或全量 `tenants:migrate`  
4. 若有亚分钟调度，可再跑 `schedule:interrupt`，避免旧 `schedule:run` 占住本分钟。

`SIGTERM` 会排空 HTTP 请求（默认约 20s，见 `SERVER_SHUTDOWN_TIMEOUT`）。队列任务存在平台库，优雅重启不会丢队；不兼容的任务类型或载荷仍会失败，发布前要保证任务格式向前兼容。

蓝绿时两边共享 Postgres / Redis / 队列表与 `APP_KEY`：切流量很干净，但**不能**让旧进程在「已删列 / 已改任务格式」的库上继续跑。

#### 只更新部分租户

多租户下，平台库一次迁移即可；**每个租户库**可单独排队迁移（运维 kind=`migrate`，与备份/恢复互斥）。适合灰度：先迁几个租户，确认无误再迁其余。

- **平台控制台**：租户列表勾选后排队迁移（一次最多 100 个）；不选则与全量排队相同。完成后在「运维」里按 `migrate` 查看。
- **命令行全量**（部署后常用）：

```shell
./laravel-go-admin tenants:migrate          # 当前进程逐个跑
./laravel-go-admin tenants:migrate --queue  # 交给 worker 并行；需已监听 tenant/slow 等队列
./laravel-go-admin tenants:status           # 看各租户 schema 是否跟上
```

未迁移的租户仍跑**同一套新二进制**。因此灰度租户迁移只安全于：**新代码能容忍旧租户 schema**（典型就是增量迁移）。若某版本硬依赖新表/新列，应尽快迁完所有租户，或先发一版只加结构、不依赖新列的代码。

关闭多租户时没有租户库，`migrate` 一次即全部。

### 反向代理

在 nginx / Caddy / ALB / Ingress 终止 TLS。将 `APP_URL` 设为对外 HTTPS 源，`TRUSTED_PROXIES` 设为代理网段（本应用在 `bootstrap/app.go` 里映射到 `m.TrustedProxies`），这样 `r.IP()`、Secure Cookie、白名单与限流才能看到真实客户端。

- 后台和访客分用域名、在 CDN 上给后台加 IP 白名单：见 [tenancy.md](tenancy.md#后台与访客分用域名)。
- 除非控制台必须共享 Cookie，否则保持 `SESSION_DOMAIN` 为空。
- 租户自定义域名与按需 TLS：[tenancy.md § 自定义域名与自动 HTTPS](tenancy.md#自定义域名与自动-https)（`/internal/tls/ask` 不得对公网开放）。
- 框架健康路由：`/up`。本应用另有 `/healthz`（存活）与 `/readyz`（含依赖检查的就绪）。
- `SIGTERM` 会排空进行中的请求（默认约 20s；可用 `SERVER_SHUTDOWN_TIMEOUT` 覆盖）。

### 会员 App 打包

运营人员在平台控制台的租户页面打包安卓 App，由一台或多台独立的打包机完成。打包机通过 HTTPS 主动向平台领取任务，不需要公网地址，也不用在本应用里登记。

服务器上：

- 让反向代理放行安装包：nginx 默认拒绝超过 1 MB 的请求，需设 `client_max_body_size 200m;`。
- 有多台 Web 服务器时，把 `FILES_DISK` 指向共享存储，安装包存在那里。
- 平台数据库和 `APP_KEY` 都要备份，并分开存放。App 的签名密钥存在数据库中，用 `APP_KEY` 加密；缺任何一个，App 都无法再在商店更新。每个 App 第一次打包后，另从其页面下载一份密钥。
- 每台打包机建一个 API 客户端（`/platform/api-clients`）：服务账户，作用域只填 `app-builds:run`，并限制为该机器的 IP。它能读取所有 App 的签名密钥。控制台开了 IP 白名单时，也要加入该 IP。

每台打包机安装 Git、Node 24、JDK 21 和 Android SDK，然后：

```shell
git clone https://github.com/wangxuancheng-dev/laravel-go-admin-app.git /opt/laravel-go-admin-app
cd /opt/laravel-go-admin-app && npm ci
cp agent.env.example agent.env   # 平台地址、API 客户端密钥、SDK 目录
chmod 600 agent.env
```

```ini
# /etc/systemd/system/app-builds.service — Windows 上改用开机启动的计划任务，运行 `npm run agent`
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

该用户须拥有此目录。每个目录只运行一个打包程序；每台一次打一个包，同一个 App 的任务依次进行。打包机中途停止时，任务满一小时后记为失败，需重新提交。更新时执行 `git pull && npm ci`，再重启服务。

### 检查清单

- [ ] `APP_ENV=production`、`APP_DEBUG=false`、强 `APP_KEY`、HTTPS `APP_URL`
- [ ] 共享 `CACHE_STORE` 与 `SESSION_DRIVER`（`database` 或 `redis`）
- [ ] `PASSWORD_BREACH_CHECK=hibp`
- [ ] 前端资源就位（`public/build/` 或已包含它们的镜像）
- [ ] 反代后设 `TRUSTED_PROXIES`；进程需绑全部网卡时设 `SERVER_HOST=0.0.0.0`
- [ ] `SERVER_BODY_TIMEOUT` 足够大文件上传（本应用用 120）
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
npm ci
npm run build
go build -o laravel-go-admin .
# 交叉编译示例（在 macOS/Windows 上为 Linux 服务器构建）：
# $env:GOOS = "linux"; $env:GOARCH = "amd64"; go build -o laravel-go-admin .
```

服务器上放置：

- `laravel-go-admin`
- `.env`
- `public/`（含 `public/build/`）
- `bootstrap/ssr/`（开启[服务端渲染](#服务端渲染ssr)时）
- 可写 `storage/`

布局细节：[security.md § 二进制部署](security.md#二进制部署)。

### systemd + cron（示意）

Web 与队列用 unit；调度用 cron（框架默认）：

```ini
# /etc/systemd/system/laravel-go-admin.service
[Service]
WorkingDirectory=/opt/laravel-go-admin
EnvironmentFile=/opt/laravel-go-admin/.env
ExecStart=/opt/laravel-go-admin/laravel-go-admin
Restart=always

# laravel-go-admin-queue.service — ExecStart=… queue:work --queue=fast,tenant,slow,default
# laravel-go-admin-ssr.service（可选）— ExecStart=/usr/bin/node bootstrap/ssr/app.js
```

```cron
* * * * * cd /opt/laravel-go-admin && ./laravel-go-admin schedule:run >> /dev/null 2>&1
```

也可用第三个 unit 跑 `schedule:work` 代替 cron。前面用 nginx/Caddy；若代理终止 TLS，勿把 Go 端口直接暴露公网。

**升级：** 换二进制并 `systemctl restart`（或等价）Web / 队列 / 调度时，按[平滑升级](#平滑升级)：先让新版接流量并停旧 worker，再跑破坏性迁移；增量迁移可在重启前后执行平台 `migrate --force`，然后 `queue:restart`。多租户用控制台勾选或 `tenants:migrate`。

---

## Docker Compose

根目录 [`Dockerfile`](../../Dockerfile) 编译静态 Go 二进制并复制 `public/`（含 Vite 产物）。[`docker-compose.yml`](../../docker-compose.yml) 包含：

| 服务 | 角色 |
|---------|------|
| `app` | Web（镜像默认 `CMD`），`/readyz` 健康检查，`app_storage` 卷 |
| `ssr` | [服务端渲染](#服务端渲染ssr)，来自 Dockerfile 的 `ssr` 阶段；此处默认开启，不对外发布端口 |
| `queue` | `queue:work --queue=fast,tenant,slow,default` |
| `scheduler` | `schedule:work`（容器里代替 cron `schedule:run`） |
| `postgres` / `redis` | 本地依赖（真实部署可改用托管 DB/Redis） |

```powershell
docker compose up --build -d
docker compose exec app /app/laravel-go-admin migrate --force
```

上面适合首次安装或可短暂停机的环境。**生产升级**同样走[平滑升级](#平滑升级)：先起用新镜像的 `app` / `queue` / `scheduler`，再停旧容器；破坏性 schema 变更等旧队列停干净后再 `migrate`。单机 `compose up --build -d` 会一起换掉三个服务，仍须在旧 worker 退出后再做删列一类迁移，并按需 `tenants:migrate`。

Compose 会注入 `CACHE_STORE` / `QUEUE_CONNECTION` / `SESSION_DRIVER=redis`，并把 `DATABASE_URL` 指到 `postgres` 服务。用 `.env` / `env_file` 合并密钥；前面有主机反代时设置生产用的 `APP_URL`、`APP_KEY`、`TRUSTED_PROXIES`。

说明：

- 单机共享 `app_storage` 卷适合试用。多个 app 副本时把文件迁到 S3 类磁盘（见多租户生产说明）。
- 镜像默认 `APP_ENV=production`、`SERVER_HOST=0.0.0.0`。
- 镜像自带 Postgres 16 客户端，供租户备份使用。数据库是其他版本时，把 Dockerfile 里的 `postgresql-client-16` 改成对应版本；MySQL / MariaDB 租户需自行加上 `mysqldump` 和 `mysql`。
- Postgres 和 Redis 只发布在 127.0.0.1；从别的机器访问请走 SSH 隧道。
- 可观测栈另起：`docker compose -f docker-compose.observability.yml up -d` — [observability.md](observability.md)。

---

## Kubernetes

仓库**不**附带 Helm Chart。把应用看成**同一镜像**的 **三个 Deployment**（或一个 Web + 两个 worker），`command` 不同：

| 工作负载 | `command` |
|----------|-----------|
| web | `["/app/laravel-go-admin"]` |
| queue | `["/app/laravel-go-admin", "queue:work", "--queue=fast,tenant,slow,default"]` |
| scheduler | `["/app/laravel-go-admin", "schedule:work"]` — **replicas: 1**（代替 cron `schedule:run`；任务另有 `OnOneRunner()`） |

共同要求：

- **Secret / ConfigMap** 承载与[环境变量](#环境变量)相同的配置（`APP_KEY`、`DATABASE_URL`、`REDIS_URL`、`TRUSTED_PROXIES` …）。
- **外部** Postgres 与 Redis（或 Operator）；不要依赖仅 Compose 可用的服务 DNS。
- **文件**：仅单 Web 副本时可用 PVC；否则用对象存储作 `FILES_DISK` / `PUBLIC_FILES_DISK` / `TENANT_BACKUP_DISK`。
- **SSR**（可选）：示例把它作为 Web Pod 里的第二个容器运行，镜像由 `docker build --target ssr` 构建。不需要时删掉它和 `INERTIA_SSR`。
- Web Pod **探针**：存活 `GET /healthz`，就绪 `GET /readyz`。
- **Service + Ingress**（或 Gateway）终止 TLS；设置 `APP_URL` 与指向 Ingress/网段的 `TRUSTED_PROXIES`。
- 发布：优先[平滑升级](#平滑升级)（新版接流量并停旧 worker 后再迁破坏性变更）。增量迁移时可在切流量前后跑平台 `migrate --force`；再 `queue:restart`。多租户用控制台勾选或 `tenants:migrate`（可选 `--queue`）。

最小起步清单（改镜像、密钥、主机）：[`docs/deploy/k8s/`](../deploy/k8s/)。仅为示例，不是受支持的生产 Chart。

```powershell
# 编辑 image 与 secret 之后
kubectl apply -f docs/deploy/k8s/
```

---

## Laravel Cloud

[Laravel Cloud](https://laravel.com/cloud) 是框架提供的托管路径：推送到 Git，由 Cloud 构建、迁移并滚动发布。适合**不想自己跑** Web / 队列 / cron 的情况。本仓库文档默认仍以自建为主；Cloud 为可选。

在 Cloud 环境里配置构建与部署命令（与框架 [deployment 指南](https://laravel.com/go/docs/deployment#deploying-to-laravel-cloud) 相同）：

```shell
# 构建
npm ci && npm run build
go build -o app .

# 部署
./app migrate --force
```

对本应用有关的注意点：

- Cloud 会设置监听地址 / 端口并信任其代理 — 通常不必再设 `SERVER_HOST` / `SERVER_PORT`，也不用手写 `TRUSTED_PROXIES`。
- 打开环境的 **Scheduler** 开关，由 Cloud 每分钟跑 `schedule:run`（无需自建 cron）。
- 托管队列按框架 queues 指南设 `QUEUE_CONNECTION=cloud`；否则使用你在 Cloud 里配置的、能跑 worker 的连接。
- 上传优先用 Cloud 对象存储（或任意 S3 兼容盘）— 多实例或重新部署时，本地 `storage/` 不如共享盘可靠。
- **多租户：** 开启时仍要设 `TENANCY_ENABLED`、`PLATFORM_HOST`、`TENANCY_BASE_DOMAIN` 与**共享** `CACHE_STORE`；若用自定义域名与 `/internal/tls/ask`，仍须自行处理。
- 本应用的 `prodguard` 仍然生效：生产需要真实 `APP_KEY`、`APP_DEBUG=false`，以及非 file/array 的缓存与会话驱动。

Cloud 产品文档见 [laravel.com/cloud/docs](https://laravel.com/cloud/docs)，此处不重复展开。

---

## 相关文档

- 框架：[Deployment](https://laravel.com/go/docs/deployment)（已安装的 `go.laravel.com` 模块内亦有 `docs/deployment.md`）— 构建、`/up`、优雅停止、cron `schedule:run`、Laravel Cloud
- [security.md](security.md) — 响应头、白名单、二进制布局
- [tenancy.md](tenancy.md) — 多主机与多机；租户运维里的 `migrate` 与 `tenants:migrate`
- [observability.md](observability.md) — 生产追踪与指标
- [getting-started.md](getting-started.md) — 本地安装
