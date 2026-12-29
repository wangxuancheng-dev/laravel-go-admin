# 多租户（每租户一库）

两个控制台：**平台**运营方管理租户；**租户**管理员使用 RBAC 与业务模块。

关闭租户（默认）时默认库即唯一租户，仅租户控制台响应。开启租户时默认库成为平台库：存 `tenants`、`tenant_domains`、`tenant_operations`、队列表与平台运营方。

平台运营方是平台库的 `users`。同一套用户、角色与操作日志页面挂在 `/platform` 下（租户的在 `/admin` 下），用平台范围权限与角色（`admin`、`viewer`），运营方与租户用户永不共用表。用下列命令创建首位运营方：

```powershell
laravel admin:create --name Ops --email ops@example.com   # 会提示输入密码
```

## 启用

```ini
TENANCY_ENABLED=true
PLATFORM_HOST=admin.example.com
TENANCY_BASE_DOMAIN=example.com
DATABASE_URL=postgres://...   # 平台库；或 mysql:// / mariadb://（见 README）
TENANCY_STORAGE=              # 可选；租户 SQLite 文件与本地备份，默认 storage/
TENANCY_DB_MAX_CONNECTIONS=5  # 每租户库连接上限
TENANT_SCHEDULE_SHARDS=8      # EnqueueTenantSchedule 分片数（id % N）
TENANT_BACKUP_DISK=s3         # 可选；备份存放处，默认 storage/backups
TENANT_BACKUP_DAILY=true      # 每天 03:00 为每个 ready 租户排队备份
TENANT_BACKUP_ENCRYPT=true    # 可选；用 APP_KEY 加密载荷（.enc）
```

本地 `PLATFORM_HOST=platform.localhost` 与 `TENANCY_BASE_DOMAIN=localhost` 无需改 DNS：浏览器将 `*.localhost` 解析到 127.0.0.1。

## 本地登录

`laravel migrate` 与 `laravel db:seed` 之后：

| 控制台 | URL | 账户 |
|---------|-----|----------|
| 平台 | http://platform.localhost:8000/login | Seed（仅首次）：`admin@example.com` / `Admin123`，`demo@example.com` / `Demo1234`（demo 为平台 `viewer`）。已存在用户时 seed 跳过。或 `laravel admin:create`。 |
| 租户 | http://{code}.localhost:8000/login | 首位管理员在平台控制台供应租户时创建——不是上表邮箱。 |

`http://127.0.0.1:8000` 与裸 `http://localhost:8000` 返回 **404**：Host 既不是 `PLATFORM_HOST` 也不是已知租户。

租户的 `/` 是面向访客的首页（`resources/js/pages/public/Home.tsx`）；员工从 `/login` 登录或打开 `/admin`。平台的 `/` 直接进入平台控制台。

## 请求流程（web 与 api 组）

API 路由也跑 `tenancy.Resolve`。Bearer 保护的 `/api/v1/*` 随后跑 `auth.Via`（个人访问令牌）与 `authz.LoadUser`。见 [api.md](api.md)。

1. `tenancy.Resolve` 读主机：
   - `PLATFORM_HOST` → 默认库上的平台作用域；
   - `tenant_domains.host`，或 `{code}.TENANCY_BASE_DOMAIN` → 该租户库上的租户作用域（仅 `ready` 状态；`pending`/`suspended` 返回 HTTP 503 与平静不可用页，非调试栈）；
   - 其他 → 404。

   查找仅在 `tenancy:host:{host}` 下缓存租户 id 一分钟（未知主机不缓存；加密的 `DatabaseURL` 从不缓存），再从平台库加载租户行。`tenants.SetStatus`、`Restore` 与 `Delete`（在 `actions/tenants`）用 `tenancy.Forget` 清除租户主机；其他改租户状态、数据库 URL 或域名的也必须调用。使用所有进程共享的缓存（`CACHE_STORE=database` 或 `redis`），队列 worker 的变更才能立即到 Web 服务器；`memory` 时每进程最多一分钟仍可能服务旧 host→id 映射。
2. `auth.Session` 从绑定库加载用户。
3. `tenancy.GuardSession` 登出在另一租户或控制台登录的会话（`tenancy.BindSession` 在登录时记录控制台），故经 `SESSION_DOMAIN` 共享的 cookie 不会跨租户。仍有 auth 用户 id 但丢失控制台绑定的会话会登出，除非 remember-me cookie 刚恢复登录（或测试中 `ActingAs`）。
4. `authz.LoadUser` 一次加载角色与权限；`authz.Permission` 保护路由。
5. `tenancy.RequireScope` 对另一控制台的路由返回 404。

## 代码规则

- 租户数据：用请求或任务的 `ctx` 查询；已绑定租户库。
- 从租户代码访问平台表：`tenancy.Platform(ctx)`。
- 缓存与限流器由所有租户共享。文件盘默认共享 `FILES_DISK` / `PUBLIC_FILES_DISK`，除非租户有平台配置的 `storage_config`（则 `tenancy.PrivateDisk` / `PublicDisk` 打开该 S3 bucket）。租户代码写入须作用域化：
  - 缓存：`tenancy.Cache(ctx).Put(ctx, "plan", v, ttl)` 而非 `cache.Put`；
  - 限流与其他原始键：`tenancy.Key(ctx, "login:"+email)`；
  - 文件：`tenancy.PublicDisk(ctx).Put(ctx, tenancy.FilePath(ctx, "avatars/1.png"), b)` 写入 `tenants/{id}/avatars/1.png`。
- 从请求启动的后台 goroutine 须保留绑定上下文（`context.WithoutCancel(ctx)`）。

### 防止未作用域的共享存储

`go test ./tests/lint`（亦在 CI 与可选 `.githooks/pre-commit`）扫描每个包，在下列情况失败：

- 导入 `go.laravel.com/cache`（仅允许在 `internal/tenancy` 与缓存迁移）；
- 给 `rate.Check` / `Hit` / `Clear` / `Attempt` 的键不是 `tenancy.Key(…)` 或同函数内由其赋值的变量；
- 给 `storage` 函数或盘方法的路径不是 `tenancy.FilePath(…)` 或同函数内由其赋值的变量（`actions/tenants` 自己在 `tenants/{code}` 下存备份；所有租户共享的路径标 `// tenancy:shared`）；
- 注册未嵌入 `tenancy.Job`、`tenancy.PlatformJob` 或 `tenancy.ConsoleJob` 的队列任务；
- 在 `internal/tenancy` 外调用 `queue.Dispatch`（用 `tenancy.Dispatch`，唯一任务才能盖上租户 code）。

检查读语法非类型：无法跟随另一函数建的键，故在调用旁构建作用域键。

启用 git 钩子一次：`git config core.hooksPath .githooks`。

## 队列任务

每个任务通过嵌入下列之一声明操作哪个库：

```go
type SendInvoice struct {
    tenancy.Job          // 租户数据
    InvoiceID int64
}

type RunTenantOperation struct {
    tenancy.PlatformJob  // 平台数据
    OperationID int64
}

type ImportUsers struct {
    tenancy.ConsoleJob   // 派发它的控制台
    ImportID int64
}
```

`tenancy.Enter` 将租户 id 作为隐藏日志值放入上下文，队列将隐藏值带入任务。Worker 上 `tenancy.BindTenant` / `BindConsole` 读回并绑定任务：

| 情况 | `Job` | `ConsoleJob` | `PlatformJob` |
|-----------|-------|--------------|---------------|
| 租户关 | 默认库 | 默认库 | 平台库 |
| 有租户 id | 该租户 | 该租户 | 平台库 |
| 无租户 id（平台控制台 / 未绑定命令） | 失败 `tenancy.ErrNoTenant` | 平台库 | 平台库 |
| 租户已删 | 任务删除 | 任务删除 | — |
| 租户 pending 或 suspended | 释放 5 分钟 | 释放 5 分钟 | — |

计划任务与命令未绑定：用 `tenancy.EachTenant(ctx, fn)`（或按片的 `EachTenantShard`）循环按租户派发（见 `commands/schedule.go`）。队列表在平台库，一个 `laravel queue:work` 服务所有租户。

派发任务用 `tenancy.Dispatch`，不要用 `queue.Dispatch`。唯一任务锁在共享的默认缓存上，框架不会按租户隔离，所以 `tenancy.Dispatch` 会把当前租户 code（或 `platform` / `default`）写进 `Job` / `ConsoleJob`，唯一任务的 `UniqueID` 再用 `tenancy.UniqueKey` 带上该 code。用 `UniqueFor` 而不是不限期的 `Unique`，丢失或被清掉的任务就不会一直占着锁。

### 租户级定时（`Module.TenantSchedules`）

需要按自选周期（十几秒 / 每分钟 / 每几分钟等）在每个 ready 租户上跑的工作，注册 `Module.TenantSchedules`，不要自己再写一条全量 `EachTenant` 的 cron：

```go
TenantSchedules: []module.TenantSchedule{{
    Name: "acme.sync", Expression: "Every thirty seconds", Description: "Pull remote state.",
    Every: (*schedule.Task).EveryThirtySeconds,
    Run:   syncOnce,           // ctx 已绑定该租户库
    Queue: "fast",             // 跑一分多钟用 "tenant"
    // SkipIfBusy: module.Bool(false), // 允许重叠（如 30s 触发 / 70s 跑完）
}},
```

`commands.Tasks` 会把每条展开成平台计划任务，到点只调用 `jobs.EnqueueTenantSchedule`。按 `TENANT_SCHEDULE_SHARDS`（默认 8）推送轻量的 `DispatchTenantScheduleShard`（队列 `fast`）；每个分片再为该片内 ready 租户派一条 `RunTenantSchedule`，队列取自 `Queue`（默认 `fast`；长任务用 `tenant`，以免堵住短任务；备份/迁移仍走 `slow`）。

- **SkipIfBusy**（默认 true）：同租户同任务名仍在跑则跳过本拍。设 `module.Bool(false)` 可后台重叠。
- **Timeout / LockTTL**：`fast` 默认 1 分钟，`tenant` 默认 3 分钟；忙锁 TTL 默认跟 Timeout。
- 扩容：加大 `TENANT_SCHEDULE_SHARDS`，并增加 `queue:work` 副本（可按 `fast` / `tenant` / `slow` 分舰队）。冲几万户时先加分片与机器，注册 API 不用改。

| 规模（示意） | `TENANT_SCHEDULE_SHARDS` | `queue:work` |
|--------------|--------------------------|--------------|
| 几十租户、定时很轻 | `8`（默认） | 一进程 `--queue=fast,tenant,slow,default --concurrency=4`～`8` 即可 |
| 几百租户或定时较密 | `16`～`32` | 拆 `fast` / `tenant` / `slow`；按积压加 concurrency 或副本 |
| 上千～上万 | `32`～`64`+ | 先加分片与机器；`concurrency` 是全局槽，不是每租户一个 |

改 `TENANT_SCHEDULE_SHARDS` 只动 `.env`，重启调度与听 `fast` 的 worker。名单里多写暂时空的队列名几乎无成本。带银行采集的部署（如 hook-saas）另有 `collect` / `payouts` 与卡数公式，见该仓库 tenancy 文档。

备份/迁移不要挂在这些定时上，继续用 `slow` 上的 `RunTenantOperation`。

**以后（尚未实现）：平台按租户配置间隔。** 继续用现在的分片入队与 `fast` / `tenant` 队列。业务需要时，在平台侧按「租户 + 任务名」存间隔/启停；每次 `Run` 结束用该配置 `Delay` / `DelayUntil` 派下一次，改 10s→30s 只影响该租户下一拍。部署后可用一条较粗的 `TenantSchedules` 或一次性入队给断档的租户补种。不要指望改 Go 里的 `Every` 热更新——那是编译期的；动态周期放在 job + 平台配置里。

`bootstrap` 若 `jobs.All` 中任务未嵌入上述任一类，或覆盖 `Middleware()` 却未将 `BindTenant` / `BindPlatform` / `BindConsole` 列首位则拒绝启动；未绑定任务会静默 touching worker 启动时的库。`TenantSchedule` 重名也会拒绝启动。

## 生命周期（平台控制台）

| 步骤 | 发生的事 |
|------|--------------|
| 创建（`POST /platform/tenants`） | 校验 code（slug、唯一）、域名与 DB URL；用 `APP_KEY` 加密存 URL；创建库（默认 `storage/tenants/{code}.sqlite`），跑 `migrations.Tenant()`，同步权限并从表单创建首位管理员。失败则删租户行；表单显示通用消息，原因写服务端日志。 |
| 暂停 / 恢复（`POST` / `DELETE …/{tenant}/suspension`） | `ready` ⇄ `suspended`。 |
| 运维（`POST …/{tenant}/operations`，`kind=…`） | 排队为 `RunTenantOperation`，记入 `tenant_operations` 并在租户页显示。每租户同时一项（丢失项一小时后释放租户）。 |
| 重试（`POST /platform/operations/{operation}/retry`） | 对失败运维再次排队，相同 kind（恢复时相同备份），规则相同。`/platform/operations` 列所有租户运维，可按租户 code、kind、状态筛选。失败发布 `events.TenantOperationFailed`，通知每位持 `platform.tenants.manage` 的运营方（`tenant_operation.failed`，仅平台通知偏好）。 |
| 更换数据库（`PUT …/{tenant}/database`） | 仅 suspended 且无运行中运维。自有连接打开新 URL 并要求其中有 `users` 表（缺 SQLite 文件拒绝创建），再存 URL、关旧池并忘记缓存主机。不复制数据：先恢复或复制。`storage/tenants` 下旧 SQLite 由每日孤儿清理删除。 |
| 更换存储（`PUT …/{tenant}/storage`） | 仅 suspended 且无运行中运维。探测 S3 兼容 bucket（MinIO / R2 / AWS），加密存 `tenants.storage_config`。该租户私有与公开文件操作都用该盘；路径仍为 `tenants/{id}/…`。空 / `DELETE …/storage` 回到共享 `FILES_DISK` / `PUBLIC_FILES_DISK`。保存不复制对象——跑 `migrate_storage`。 |
| 探测存储（`POST …/{tenant}/storage/probe`） | 与更换存储相同字段；put/get/delete 检查但不保存。 |
| 套餐（`PUT …/{tenant}/plan`） | `plan`，可选 `trial_ends_at` / `plan_expires_at` 为 `tz` 的 `YYYY-MM-DD`（含当日）或 RFC 3339。省略日期则清除。 |
| 套餐（`/platform/plans`） | 套餐是平台库 `plans` 行：slug（创建后固定）、名称、订阅计费的 Stripe 价格、租户是否可在结账购买、显示顺序。新套餐复制所基于套餐的特性与限制，并为模块后来新增的特性与限制保留该套餐档位。有租户的套餐不能删，也不能删 `free`（失效或未知套餐回退档）。Stripe webhook 将订阅价格映射回套餐。 |
| 套餐截止 | 付费套餐在 `plan_expires_at` 降 free，未设则在 `trial_ends_at`。租户列表可按 `ending=7`、`30` 或 `expired` 筛，仪表盘统计 7 天内结束的套餐。Billing 每日任务（`remind-ending-plans`，09:00 UTC，`Module.Schedule`）提前 7 天与 1 天发 `plan.ending`：给每位持 `platform.tenants.manage` 的运营方，并在每个 ready 租户内给持 `billing.manage` 的用户。 |
| 用量排名 | API 调用按租户在其作用域缓存计量（`metering`），故每小时计划任务（`roll-up-tenant-usage`）将每个 ready 租户近 14 天复制到平台库 `tenant_usage`，保留 90 天。平台仪表盘据此排名近 7 天前十租户。 |
| 探测（`POST …/{tenant}/probe`） | 自有连接打开租户库检查租户 schema，不碰共享池或租户状态。恢复 pending/suspended 前有用。 |
| 导出（`GET /platform/tenants/export`） | 租户列表 CSV，带列表筛选（`q`、`status`、`plan`、`tag`、`ending`），每批 500 读。类公式单元格加引号。 |
| 资料（`PUT …/{tenant}`） | 名称、自定义域名、内部 `notes`、最多 10 个 `tags`（`tenant_tags`）。租户列表搜 notes 并按 `tag` 筛。 |

| 运维 | 要求 | 作用 |
|-----------|----------|------|
| `migrate` | — | Pending 迁移 + 新模块权限；成功存 `schema_version` 指纹。租户列表从该指纹与最新 migrate 运维推导 schema 状态（`current` / `pending` / `migrating` / `failed`）。`laravel tenants:migrate` 部署后对每租户同样做，每租户记一项运维以免与备份/恢复重叠；忙碌租户使命令失败。`--queue` 交给 worker 并行。 |
| `backup` | — | SQLite：`VACUUM INTO`；Postgres：`pg_dump`；MySQL/MariaDB：`mysqldump --single-transaction`。在临时目录制作后流到备份盘 `tenants/{code}/{time}.sqlite|.sql|.mysql.sql`；`TENANT_BACKUP_ENCRYPT=true` 时用 `APP_KEY` 加密存 `.enc`。超出租户套餐限制（权益中*保留备份数*）的旧备份删除。每个 ready 租户都备份不论套餐；`backups` 特性仅让租户查看下载，且仅 `TENANT_BACKUP_DAILY=true` 时存在（否则所有套餐关闭并在权益灰显）。 |
| `restore` | suspended | 需要时解密 `.enc`。SQLite：备份拷到新文件并指向租户，无进程读被换走的文件；旧文件一日后每日孤儿清理删。Postgres：在同一事务内先删除库中所有表（包括新版本新增的），再用 `psql` 重放。MySQL/MariaDB：用 `mysql` 做同样的事；MySQL 每表提交，中途失败时只剩已恢复的表，排除原因后重新恢复即可。 |
| `delete` | suspended | 最终备份，删租户与域名，删 SQLite 文件。Postgres/MySQL 库留给你自行 drop。 |
| `migrate_storage` | suspended | 从共享私有与公开盘复制 `tenants/{id}/` 到租户配置的 bucket（相同相对路径）。须已保存 `storage_config`。 |

Postgres 备份恢复需 worker `PATH` 上匹配主版本的 `pg_dump` / `psql`；MySQL/MariaDB 需 `mysqldump` / `mysql`（密码经临时选项文件，永不命令行）。租户库 URL 可为 `sqlite:`、`postgres://`、`mysql://` 或 `mariadb://`，`DATABASE_URL` 亦然。先建 MySQL/MariaDB 租户库，`utf8mb4` 与大小写不敏感排序（`utf8mb4_0900_ai_ci`；MariaDB 10.10+ `utf8mb4_uca1400_ai_ci`，更老 `utf8mb4_unicode_520_ci`），表取库默认，搜索依赖排序规则忽略大小写。避免 `utf8mb4_unicode_ci`（不同 emoji 与罕见 CJK 视为相等）；重音改变含义处用 `utf8mb4_0900_as_ci`（见 README）。库用户需常规表权限。备份取一致快照（`--single-transaction`）而非表锁，故 `mysqldump` 仅需 `SELECT`（加视图/触发器时需 `SHOW VIEW`、`TRIGGER`），`--no-tablespaces` 免 `PROCESS` 权限。

### 每租户文件存储（S3 / MinIO）

默认每租户共享 `FILES_DISK` / `PUBLIC_FILES_DISK` 且路径隔离。要 bucket 隔离，暂停租户并在平台租户页设存储：

- **Endpoint** — MinIO / R2 必填（如 `http://minio:9000`）；Amazon S3 留空。
- **Path-style** — MinIO 启用（等同 `AWS_USE_PATH_STYLE_ENDPOINT`）。
- **Bucket / keys / region** — 租户自有凭证，像 `database_url` 用 `APP_KEY` 加密。
- **Public URL** — 可选 CDN 或 `Disk.URL` 的公开基址；否则 `PublicURL` 回退临时（预签名）URL。

保存后排队 **Migrate storage**，将 `tenants/{id}/` 下已有对象**复制**到新盘（共享盘原件保留）。文章正文存 `media:{id}` 引用，复制后 URL 按租户所用盘解析。

### S3 / R2 上的备份

备份用 Laravel 文件系统盘，任意 S3 兼容存储可用。设 `AWS_BUCKET` 加 `s3` 盘：

```ini
TENANT_BACKUP_DISK=s3
AWS_BUCKET=acme-backups
AWS_ACCESS_KEY_ID=...
AWS_SECRET_ACCESS_KEY=...
AWS_DEFAULT_REGION=auto                                   # R2
AWS_ENDPOINT=https://<account>.r2.cloudflarestorage.com   # R2 / MinIO
```

自有 bucket 在 `bootstrap.Options().Configure` 加 `config.S3Disk` 并在 `TENANT_BACKUP_DISK` 命名。保持 bucket 私有：备份含每租户数据。保留在每次该租户备份后运行，已删租户的备份（含最终一份）留到你删除；可用 bucket 生命周期规则过期。

## 生产说明

- Laravel `middleware.TrustHosts` 只响应 `APP_URL` 及其子域。开启租户时 `bootstrap` 换成 `tenancy.TrustHosts`，因 `tenancy.Resolve` 已对非平台主机、非租户子域、非已注册租户域名返回 404。关闭租户时保留框架检查。
- 将 HTTP 服务器、队列 worker 与调度器跑为**独立进程**（Compose 已分 `app` 与 `queue`）。`QUEUE_CONNECTION=sync` 时任务在请求内运行，无需 worker。
- Web 与 worker 可跨机扩展：共享 `QUEUE_CONNECTION`（`redis` 或 `database`），用 `laravel queue:work --queue=fast,tenant,slow,default` 监听（可选 `--concurrency=N`）。租户定时较重时建议 `fast` / `tenant` / `slow` 分舰队。一队 worker 仍可服务所有租户；部署后 `laravel queue:restart`。
- 调度器可在每台主机跑：`commands/schedule.go` 每项标 `OnOneRunner()` 仍只跑一次（长跑加 `WithoutOverlapping`）。多数项只派发任务，重活仍在 worker。
- 多机时所有共享须离机：
  - `CACHE_STORE=database` 或 `redis`，永不 `memory`：租户查找、密码重置 token、模拟链接、限流、API 配额、唯一任务锁与调度器 `OnOneRunner` 锁都在缓存。
  - `SESSION_DRIVER=database` 或 `redis`。
  - `FILES_DISK`（导入、导出、上传分块）与 `PUBLIC_FILES_DISK`（头像、媒体）命名共享盘如 `s3`。默认框架 `local` 与 `public` 盘是单机目录：worker 读不到 web 收的导入，其他 web 对已上传媒体 404。有 `storage_config` 的租户用该 S3 bucket；没有的仍要共享盘。
  - `TENANT_BACKUP_DISK` 也须共享盘，否则每机各自备份。
  - 套餐、套餐特性矩阵与限制从平台库读，每进程缓存 30 秒，编辑在该时间内到达各服务器。
- 每进程为服务过的租户保留连接池。空闲连接一分钟后关闭，一小时未用的池关闭，故打开连接跟随活跃租户，每租户最多 `TENANCY_DB_MAX_CONNECTIONS`。按（活跃租户数 × 该上限 × 进程数）规划 Postgres/MySQL `max_connections`。
- SQLite 租户仅适合单机；多机跑应用时用 Postgres 或 MySQL。每日任务删无租户指向、超过一天的 SQLite 文件，如恢复时被另一进程持有替换的。
- 除非控制台必须共享 cookie，保持 `SESSION_DOMAIN` 空；`GuardSession` 两种情形都保护。
- TLS 终结代理后，将 `TRUSTED_PROXIES` 设为代理 CIDR（见 `.env.example`）；否则 IP 白名单、限流与 Secure cookie 看到代理地址而非访客。
- 轮换 `APP_KEY` 会使存量的租户 URL 与 `storage_config` 无法解密；先重新加密。
- 生产将 `TENANT_BACKUP_DISK` 指向对象存储；服务器磁盘上的备份撑不过丢机。

## 后台与访客分用域名

要在 CDN 上只让指定 IP 访问后台，就给后台和访客各用专门的域名：

| 域名 | 能打开 | CDN |
|------|--------|-----|
| `PLATFORM_HOST`（多个用逗号分隔） | 平台控制台 | IP 白名单 |
| 租户域名，「仅后台」 | `/admin`、`/login` 等登录页、`/api/v1`；`/` 进入后台 | IP 白名单 |
| 租户域名，「仅访客」 | 首页、`/members`、`/pay`、`/support`、`/api/public/v1` 等 | 放开 |
| `{code}.TENANCY_BASE_DOMAIN` | 没有专用域名的那部分；两种专用域名都有后，什么都打不开 | |

- 租户要有自己的独立域名才能区分，一个就够：把 `www.a.com` 设为「仅访客」，`{code}` 子域名就只剩后台；把 `admin.a.com` 设为「仅后台」，它就只剩访客页。前一种情况，CDN 只给这一个子域名加白名单，不要给整个泛域名加，其他租户的访客也在用。
- 套餐含 `custom_domains` 的租户可以自己加域名，每个域名都计入套餐上限。平台运营人员可以给任何租户加域名、设用途。
- 用错域名返回 404。支付回调（`Module.OpenWeb`）在所有域名上都可用。
- `PLATFORM_HOST` 上的 `/payments/` 和 `/stripe/webhook` 要在 CDN 放开：租户订阅付款在那里确认。租户联系平台客服的 `/support` 也在那里。
- 第三方登录会回到发起登录的域名：每个后台域名都要登记 `/auth/{provider}/callback`，每个访客域名都要登记 `/members/auth/{provider}/callback`。
- `/api/v1` 跟后台走：外部系统对接时，也要把它们的 IP 加白，或留一个「后台和访客」域名。
- 只有当前所在的地址改完后仍能打开后台，才能把域名设为「仅后台」，以免把自己锁在外面。平台运营人员随时可以改回来。
- 邀请、代登录和通知链接指向后台域名；分享链接、客服挂件和发给访客的邮件指向访客域名（优先主域名，否则取最早添加的）。
- 未开多租户时，改用 `CONSOLE_HOSTS` 和 `PUBLIC_HOSTS` 指定。
- 通行密钥只在添加它的域名上有效。
- 源站只放行 CDN 的 IP，否则白名单可以被绕过；`TRUSTED_PROXIES` 设为 CDN 的网段。
- CDN 要遵循源站的 `Cache-Control`，不要强制缓存页面。构建产物（`/build/assets/`）文件名带哈希，缓存一年；其余没有自带缓存头的响应都是 `private, no-cache`（`middleware/cache.go`），所以发版不用清缓存。

代码里，`tenancy.RequirePurpose` 限制路由组，`tenancy.ConsoleURL` 生成后台链接，`tenancy.HostURL` 生成访客页链接；在请求里生成给访客的链接用 `tenancy.VisitorURL`。

## 自定义域名与自动 HTTPS

启用 `custom_domains` 套餐特性的租户（默认：`pro` 与 `enterprise`，受 `custom_domains` 套餐限制）可在 `/admin/domains` 附加自定义域名（需 `domains.manage`）。

1. **所有权验证**：
   - 自助域名以 `pending` 起步，随机 `verification_token`（`verify=<hex>`）。未验证域名被主机路由拒绝（`404`）。
   - 验证通过当 DNS 有其一：
     - `_verify.<host>`（或 `<host>`）上 **TXT** 记录匹配 `verification_token`，或
     - `<host>` 上 **CNAME** 指向 `<code>.<TENANCY_BASE_DOMAIN>`。
   - 租户或平台运营方可按需触发验证，计划任务 `verify-pending-domains` 每五分钟轮询 pending 域名。
   - 平台控制台直接添加的域名立即标 `verified`。

2. **域名用途**：每个已验证的域名可选「后台和访客」「仅后台」或「仅访客」，在 `/admin/domains` 或平台的租户页设置；同一用途可以有多个域名。见[后台与访客分用域名](#后台与访客分用域名)。

3. **反向代理按需 TLS（`GET /internal/tls/ask?domain=<host>`）**：
   - 仅对平台主机、**ready** 租户基础子域，或属于 **ready** 租户的 **verified** 自定义域名返回 `200`；否则 `404`。
   - **切勿将 `/internal/tls/ask` 暴露到公网**——仅允许反向代理在 localhost 或私有网络访问。

使用 Caddy 按需 TLS 的 `Caddyfile` 示例：

```nginx
# Caddyfile (Caddy On-Demand TLS)
{
    on_demand_tls {
        ask http://127.0.0.1:8080/internal/tls/ask
    }
}

https:// {
    tls {
        on_demand
    }

    @internal path /internal/*
    respond @internal 404

    reverse_proxy 127.0.0.1:8080
}
```

设 `TRUSTED_PROXIES=127.0.0.1/32`（或 Caddy 私有 CIDR），以信任 `X-Forwarded-For` 与 `X-Forwarded-Proto`。