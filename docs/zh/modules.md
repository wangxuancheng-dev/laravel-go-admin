# 模块

功能包通过进程内注册表（`internal/module`）挂入各控制台。模块编译进二进制；没有进程外插件运行时。可选集成（登录提供商、邮件驱动等）是[插件](plugins.md)：位于 `plugins/<name>` 的包，加上在 `modules/<name>` 中通过下列钩子接入的模块。

## 目录结构

```text
internal/module/        Module 类型与注册表
modules/
  core/                 基础：仪表盘；用户、角色、日志、API、个人资料、通知、Webhook
  articles/             示例业务模块（套餐功能：articles）
  tasks/                第二个示例模块（可排序列表 + 批量操作）
  announcements/        工作区公告（已读状态与置顶）；平台广播复制到每个租户
  appbuilds/            平台：由打包机（`laravel-go-admin-app`）打包工作区的安卓 App，并保存其签名密钥与安装包
  media/                基础：上传、软删除、已注册 usable 的「被引用」链接
  approvals/            基础：控制台开启后，退款、钱包调账和提现须由第二人批准
  privacy/              基础：工作区开启后，隐藏客户手机号、邮箱和银行账号的一部分
  payments/             基础：支付核心（创建 / 通知 / 门户 / 退款 / 对账）、凭证、产品、租户授权、收款方式、平台银行代码
  dictionaries/         代码/值字典 + 按 code 的缓存 API
  settings/             基础：工作区 + 平台设置（KV：站点名、支持邮箱、时区）
  orders/               访客订单（`orders`）：公开创建与支付，由 payments 的 Paid / Failed 事件结算；管理端列表与取消
  members/              功能：客户档案；访客注册/验证/登录 / 忘记密码重置 / 账户订单（`member_id` 经 `/members/orders`；依赖 orders）
  wallet/               功能：余额账本（wallet_accounts、wallet_entries），由支付核心事件驱动；/wallet 页面；租户充提申请 + 平台审核；平台手工调账
  billing/              「我的套餐」；经 payments 结账/门户（Stripe），或经 billing 范围的平台产品一次性延长套餐
  platform/             基础：平台控制台（租户、运维、套餐、权益）
  smtp/                 插件模块：SMTP 邮件、工作区自有邮件服务器（套餐功能：custom_mail）
  feishu/               插件模块：工作区飞书群与飞书登录应用
  dingtalk/             插件模块：工作区钉钉群与钉钉登录应用
  wecom/                插件模块：工作区企业微信群与企业微信登录应用
  oss/, cos/            插件模块：阿里云 OSS 与腾讯云 COS 存储盘（S3 兼容，来自 env）
  telegram/             插件模块：工作区 Telegram 会话用于团队告警
  sms/                  插件模块：短信验证码登录 / 密码重置、短信告警（阿里云、腾讯云）
  stripe/               插件模块：Stripe Checkout / Portal / Webhook 作为 PaymentProvider
  wechatpay/            插件模块：微信支付 native / JSAPI / H5 收款作为 PaymentProvider
  alipay/               插件模块：支付宝 page / wap / QR 收款作为 PaymentProvider
  ocean/                插件模块：Ocean / 海洋支付收款 + 代付（编写打款渠道的参考，未安装）
```

平台与租户各自保存支付凭证与产品。平台将产品授权给租户（`tenant_payment_products`）；租户在 `collect_methods` 中启用收款方式（`source` = `platform` 或 `local`）。访客经 `/pay` 与 `/api/public/v1/payments/methods|collect` 列出并支付（仅收款；渠道代付仍仅供钱包/管理端流程）。平台拥有银行代码目录（`payments.Banks`：供 `/pay` 选择的 VN 与 CNY 列表）。需要渠道专用代码的渠道保留 `MapBankCode`（Ocean 映射 `VN_*`；国内代付驱动在 API 有文档时对 `CN_*` 映射）。`requires_bank` 的产品须从目录中选择；其余可省略银行，或在币种有目录时仍可从列表选择。

订单（`modules/orders`）在其之上：`POST /api/public/v1/orders`（`source`、`source_id`、以整币为单位的 `amount`、可选 `metadata`）保存订单，并快照收款方式产品的 `{sku, name}`（访客自定金额，故订单不从访客取数量或名称），再以 `source=order`、`source_id` = 订单 id 及 metadata 中的 `order_id` 创建收款支付。客户端 `metadata`（最多 20 个键；`order_id` 等保留键被忽略）会回显在支付载荷并保留在订单/支付行。`POST /api/public/v1/payments/collect` 上同样可使用 `metadata`。模块在 `payments.Paid` / `payments.Failed` 上的监听器（经 `Module.Listeners` 注册）在校验金额与币种后标记订单；`GET /api/public/v1/orders/{number}` 报告状态。

经支付产品的套餐续费：平台为其定价（平台 → 套餐：支付价、币种、每次支付天数）并将产品标为 `scope_use` billing 或 both。`/admin/billing` 则与 Stripe 并列列出这些产品；结账在平台库上调用 `payments.CollectBillingProduct`，回调在平台主机；`billing.Renew` 监听器在 `Paid` 时从当前到期日（同一套餐仍在运行）延长到期。同一定价套餐也可从匹配的钱包余额支付（结账时 `wallet: true`）：billing 借记租户账本并记录 `provider=wallet` 的已付支付，使 `Renew` 只跑一次。有 Stripe 订阅的工作区仅通过 Stripe 续费。

## 声明模块

模块是一个值，不是接口。它声明为各控制台增加什么：

```go
var Module = module.Module{
	Name: "articles",
	Tenant: module.Console{
		Permissions: []module.Permission{{Slug: "articles.view", Name: "View articles", Group: "Articles", Roles: []string{"editor"}}},
		Menus:       []module.MenuItem{{Title: "Articles", Href: "/articles", Icon: "FileText", Permission: "articles.view"}},
		Migrations:  []db.Migration{{Name: "2026_12_03_093016_create_articles_table", Run: createArticlesTable}},
		Routes:      routes,
		API:         apiRoutes,
	},
	Demo: demo, // 仅 `db:seed` 的示例数据
}
```

| 字段 | 使用者 |
|-------|---------|
| `Permissions` | `actions.SyncPermissions`：在 `db:seed` 与每次租户迁移时创建缺失权限。新权限授予 `admin` 及 `Roles` 中的角色；已有授权不再改动。 |
| `Roles` | 除 `admin` 外该控制台的默认角色，由 `SyncPermissions` 创建，如 `editor` 或平台 `viewer`。权限的 `Roles` 必须命名其中之一。 |
| `Menus` | 共享 Inertia 属性 `menus`，服务端按 `Permission` 与可选 `Feature`（经 `features.Enabled` 的套餐标志）过滤。可选 `Section`（侧栏标题）、`Group`（可折叠父级如 API / System）、`Account`（不显示在侧栏；保留给调色板 / 个人资料）。 |
| `Migrations` | 合并进 `migrations.Tenant()` / `migrations.All()`；`migrate` 按名称顺序执行全部。 |
| `Routes` | 挂载在控制台已认证、记操作日志的分组内，位于 `tenancy.RequireScope` 之后，并自动加上控制台前缀：租户 `/admin`、平台 `/platform`。这里的路径，以及 `Menus`、通知和 `media.RegisterUsable` 的 `Href`，都不写前缀。每条路由用 `authz.Permission` 保护；记录级规则经类似 `articles.owned` 的检查加载记录（作者改自己的文章，`articles.manage` 改任何人的）。双控制台共用的处理器用 `tenancy.Path(r, "/users")` 重定向，页面用 `useBase()` 链接；只属于一个控制台的页面可直接写 `/admin/…` 或 `/platform/…`。 |
| `API` | 本控制台的 `/api/v1` 路由，在 token 认证、配额与计量之后挂载，位于 `tenancy.RequireScope` 之后。每条路由用 `authz.Permission`（计划门控模块用 `features.Require`）保护；`routes/api.go` 不导入任何模块。 |
| `Public` / `PublicAPI` | 仅租户控制台。访客页面与 `/api/public/v1`（支付页、公开 API）：无需登录，每访客 IP 每分钟 120 次，不受 IP 白名单限制，不记操作日志，不计套餐 API 配额。使用模块自己的路径前缀（不得用 `/admin` 或 `/platform`）与 `public.` 路由名；与任意路由一样用 `features.Require` 门控。Media 分享链接（`public.media.shared`）是示例。路由分层见 [api.md](api.md)。可被收录的页面调用 `settings.VisitorHead` 设置标题、描述和规范网址；私密页面加 `NoIndex` 中间件。 |
| `Sitemap` | 仅租户控制台。模块的公开页面，工作区在「设置 → 允许搜索引擎收录访客页面」开启后加入 `/sitemap.xml`。文章模块是示例：单篇文章可设 SEO 标题与描述、不让搜索引擎收录，或不在列表和站点地图中显示（如条款、隐私政策）。页面用 `settings.VisitorHead` 设置标题等信息：没有描述和配图时，用「设置 → 网站描述」和 logo 代替。 |
| `Module.SharedAPI` | 每个控制台都提供的 `/api/v1`。API 路径无 `/admin` 或 `/platform` 前缀（主机选择控制台），故双控制台都需要的路径只能注册一次：放在此处，不要分别写在两个 `Console.API` 里。Core 用于 `/me`、token、用户、角色、日志与用量。 |
| `Module.SharedPublic` | 每个控制台主机都提供的公开页面，规则同 `Public`。主机决定控制台，故双控制台都有的页面只在此注册一次，处理器用 `tenancy.ScopeOf` 读取当前控制台。客服的访客聊天（`/support`）是示例。 |
| `Module.Features` | 模块向租户提供的套餐权益，每项含默认包含它的档位（`free`、`pro`、`enterprise`）。每个套餐从一档起步：三个内置套餐各对应一档，平台在「平台 → 套餐」新增时保留所基于套餐的档位。它们填充平台控制台的权益矩阵与租户的*我的套餐*页。用 `features.Require{Flag: Feature}`（Web 与 API）及菜单的 `Feature` 门控模块路由。依赖安装方式的特性可设 `Available`；为 false 时该特性在所有套餐上关闭，权益页灰显但保留已保存设置。 |
| `Module.Limits` | 套餐为租户封顶的数值（用户、存储、API 调用…），每项含每档默认值、可选 `Unit`（`MB`、`days`）与 `Min`，以及*我的套餐*用的 `Used` 计数器。填充权益中的限制表；用 `quota.Current(ctx)[slug]` 读取，用 `quota.Reached` 拒绝。0 表示无限制。 |
| `Module.APIScopes` | API 客户端密钥可为模块路由申请的公开 scope，及各自授予的权限（`internal/apiscope` 收集）。 |
| `Notifications` | 本控制台模块发送的通知事件键；通知偏好页列出它们。 |
| `Demo` | 仅从 `database` seeder 运行，供应租户时不运行。 |
| `Listeners` | 事件监听器（`laravel.Listen(fn)`），在启动时为响应其他模块事件的特性模块合并（orders 与 wallet 监听 `payments.Paid`）。优先于在 `listeners.All` 里写领域反应。 |
| `Module.WebMiddleware` | 在员工认证加载之后、Inertia share 之前的 Web 中间件（访客会话、请求级加载器）。优先于为每个特性改 `bootstrap/app.go`。 |
| `Module.Share` | 额外 Inertia 共享属性；bootstrap 在默认之上合并各模块的 map。访客页面也会带上：只给后台用的，用 `tenancy.InConsole(r)` 判断后不返回。只返回本模块拥有的键（如 `payments` → `currencies`，`settings` → `name` / `logo_url`，`members` → `member_auth`）。 |
| `Module.Jobs` | 队列任务类型；bootstrap 合并进应用任务列表（含 `tenancy.CheckJobs`）。 |
| `Module.Schedule` | 「平台 → 计划任务」上列出的 cron；`commands.Tasks` 在应用自有任务之后合并。平台侧或手写 `EachTenant` 扇出继续用它。 |
| `Module.TenantSchedules` | 按自选周期的租户级定时；`commands.Tasks` 展开为 `fast`/`tenant` 上的分片入队（见 [tenancy.md](tenancy.md)）。高频按租户任务优先用它，不要再写全量 `EachTenant` cron。 |
| `Module.CSRFExcept` | CSRF 校验跳过的路径模式（签名的提供商回调）。 |
| `Module.OpenWeb` | 在 IP 白名单之前注册的 Web 路由（仍需 `tenancy.Resolve` 的提供商 Webhook）。不同于 `routes.Bare`（无会话 / 无租户）。 |
| `Sections` | 模块挂到控制台页面的片段（设置、登录安全），由 `modules/<module>/<page>.tsx` 渲染。 |
| `GroupAlerts` | 本控制台模块发到群聊的告警类型（通知事件键），插件可按类型发到不同群。 |
| `Module.Packages`、`GroupChannels`、`LoginProviders`、`WorkspaceMail`、`PaymentProviders`、`MemberPush` | 插件钩子：要安装的框架包、团队告警群聊、每工作区登录应用、工作区自有邮件服务器、支付渠道、会员手机推送。见 [plugins.md](plugins.md#钩子)。 |

## 添加模块

用下列命令脚手架起步：

```shell
go run . make:module --name=notes
```

或直接带上字段：

```shell
go run . make:module --name=assets --zh=资产 --fields "name:string:名称,price:decimal:单价,bought_on:date:购买日期,status:enum(in_use=使用中|retired=已报废):状态"
```

字段写作 `名称:类型`，后面可再加冒号和中文标签。类型有 `string`、`text`、`int`、`decimal`（两位小数）、`bool`、`date`（`YYYY-MM-DD` 固定日期）和 `enum(open=进行中|done=完成)`（第一个选项为默认值）。第一个字段是记录的名称，必须是 `string` 且必填；不写 `--fields` 时只有 `title`。时间点、关联和其他类型请手动添加。

会生成 `modules/<name>/`（含 Web/API 路由、在 `actions.go` 的 `create` 中强制租户记录数限制的示例套餐 limit、Web/API 处理器、迁移、模型，以及列表、CSV 下载与 API 列表共用的 `Filter`）、`resources/js/pages/admin/<name>/` 下的列表页和表单页、一个特性测试，并把给出的中文写入 `modules/<name>/zh.json` 和 `lang/zh.json`。命令会列出还没翻译的文案；字段标签未写入 `lang/zh.json` 前 `go test ./tests/lint` 会失败。运行 `npm run check:fix` 格式化页面。然后：

1. 命令已在 `bootstrap/app.go` 注册——通常只需这一行 `Register`。任务、cron、CSRF 例外、开放 Webhook、访客会话与共享属性放在 `Module.Jobs` / `Schedule` / `TenantSchedules` / `CSRFExcept` / `OpenWeb` / `WebMiddleware` / `Share`——不要再改 `Middleware`、`share`、`jobs.All`、`commands/schedule.go` 或 `routes/web.go`。它声明的套餐特性与限制在所有套餐上从默认值开始，即使平台已保存权益矩阵；在那里修改。
2. 运行 `laravel migrate`（或 `go run . migrate`）；既有租户在平台控制台用**运行迁移**拾取表与权限。
3. JSON 路由已在 `apiRoutes`，写入了 `handlers/openapi/openapi.yaml`，并由模块的测试文件（`moduleContracts`）与文档比对：改字段、筛选或路由时两处一起改，否则 `TestOpenAPIMatchesTheAPI` 失败；客户端需按名申请时声明 `APIScopes`。
4. 英文 UI 字符串用键（中文在 `modules/<name>/zh.json`）；在生成的特性测试里补上模块自己的规则。新语言在 `locales/catalog.ts` 注册一次。

或参照 `modules/articles` / `modules/tasks` 手写包。

同一资源的 Web 与 API 处理器共享写入路径：持久化、同步与发布事件在模块的 `actions.go`（`create`、`update`、`destroy`），两个处理器只校验输入并构造响应。

### 部门与数据范围

租户用户可隶属一个部门（访问 → 部门，树形），每个角色有数据范围：全部数据、本部门及下级、仅本部门、或仅本人。多角色用户取最宽范围。每人始终能看到自己的记录；`admin` 角色、平台控制台与服务账号 API 密钥能看到一切。

记录归属用户的模块在列表与单条加载处都应用范围，范围外记录为 404：

```go
model.Query[Task]().Scope(authz.Visible[Task](r, "user_id"))
```

`articles` 与 `tasks` 是示例：列表、`owned`、API show 与批量 `actionable` 查询都经过它；`*.manage` 允许在*其范围内*改所有人的记录。用户按自身 id 同样被范围约束（`authz.Visible[models.User](r, "id")`）。

无人可扩大自己的范围：角色范围不能宽于编辑者的；用户只能被放进编辑者范围覆盖的部门（范围受限的编辑者必须选一个）；`CanManage` 拒绝范围更宽的用户。部门本身在同一范围内列出与管理（`authz.Departments`）；只有能看到全部数据的人才能加顶级部门；有子部门或用户的部门不能删除。

### 基础模块与特性模块

| 种类 | 模块 | 处理器位置 | 谁可导入 |
|------|---------|------------------|-------------------|
| Foundation | `core`、`platform`、`settings`、`media`、`approvals`、`payments`、`privacy` | `handlers/`（除 core、platform 外自有） | 任何人：没有它们应用无法运行。登录安全、日志保留与仪表盘读 `settings`；嵌入文件用 `media`；收费经 `payments`。 |
| Feature | `articles`、`announcements`、`tasks`、`dictionaries`、`orders`、`members`、`wallet`、`billing`、`support`、`appbuilds`、插件的模块、脚手架模块 | `modules/<name>` | 仅 `bootstrap/`（注册）与 `commands/`（调度其任务）。 |

特性模块依赖 core（`models`、`authz`、`actions`）与基础模块，永不反向：core 不得导入特性模块或查其表。一个特性模块需要另一个时，在包注释中说明。

基础模块永不导入使用它的模块；它们向基础模块注册。Media 是例：settings 用 `media.SetWatermarkLoader` / `media.RegisterUsable` 注册水印加载器与工作区 logo usable，media 从不导入 settings。

### 在模块中使用 media

Media 跟踪每条记录使用哪些文件，以便库显示「被引用」并拒绝删除使用中的文件。它不了解那些记录：每个消费者在自有包中注册一次 kind：

```go
// modules/articles/media.go
func init() {
	media.RegisterUsable(media.Usable{
		Type:        "article",        // media_usages.usable_type，以及上传 source
		Label:       "Article",        // 「被引用」标签
		SourceLabel: "Article editor", // 媒体库 source 筛选
		Href:        func(id int64) string { return "/articles/" + strconv.FormatInt(id, 10) + "/edit" },
	})
}
```

然后在保存记录时调用 `media.SyncUsages(ctx, "article", article.ID, article.Title, body)`（从 Markdown 读 `media:{id}` 引用），彻底删除时 `media.ClearUsages`。给 `MarkdownField` 传 `mediaSource="article"` 以便上传归在该 source 下。标签是英文 UI 字符串；在 `resources/js/lib/locales/` 加中文或其他语言。

单文件字段（如工作区 logo）改用 `media.SyncIDs(ctx, "workspace", 1, label, logoID)`——空 id 清除引用。Settings 是示例（`modules/settings/media.go`）。

Media 仅租户控制台：路由与存储在各租户内。平台控制台特性不能引用租户媒体文件。

### 私有文件与水印

上传为公开（默认）或私有（`visibility=private`）。公开文件在公开盘稳定 URL。私有文件在私有盘，仅经 `GET /admin/media/{id}/file`（或 `/api/v1/media/{id}/file`）提供，需要 `media.view`。其 `url` 指向该路由，Markdown 中指向它的链接与 `media:{id}` 一样计为引用。

上传本身从不被改。需要水印的图片在展示处要加盖副本：带 `watermark_images` 的文章用 `media.ResolveBody(ctx, body, true)`，保存前调用 `media.PrepareWatermarks(ctx, body)` 以便失败时阻止保存。副本是 `media_variants` 中行，指回原文件，键为水印设置的指纹。再次保存或读取同一正文会复用；改设置则下次使用生成新的。把副本 URL 贴进正文或库搜索会回到原文件。删除文件会删其副本。

每张图在上传或恢复时生成长边 192px 缩略图，作为文件旁的 `thumb` 变体：公开文件公开，私有文件私有，经 `GET /admin/media/{id}/thumb` 提供。载荷中为 `thumb_url`。私有图缩略图不按查看者加盖。无法读取的图无缩略图，列表显示文件本身。

上传计入套餐媒体存储（平台 → 权益，`storage_mb`，0 为无限）。用量为所有文件大小（含已删）加其副本。将超限的上传以 422 拒绝；缩略图与水印副本总会生成。关闭租户时无限制；租户使用自有 bucket 存储时亦无限（限制保护平台存储）；库与套餐页会说明。

缩略图与 medium 副本在上传、恢复、替换或可见性变更后由队列任务 `media.MakeSizes` 绘制，大图不阻塞请求；生成前列表显示原文件。每日 `prune-orphan-media` 删除超过一天且无任何文件或副本行指向的存储对象，例如崩溃写在对象与行之间留下的。

已删文件在删除 30 天后永久清除（`media.TrashDays`，每日 `purge-media-trash`），除非仍被引用，从而不再计入存储。

上传库中已有字节（相同 SHA-256、相同可见性、未删）则返回已有文件而非再存一份：API 返回 200 而非 201，载荷含 `"existing": true`。已有文件保留自己的名称与 source。

公开图存储时去掉相机元数据：JPEG 的 EXIF、XMP、IPTC 与注释（保留方向）；PNG 的文本与 EXIF 块；WebP 的 EXIF 与 XMP 块，均不重新编码。此类元数据常含拍摄地点。私有文件逐字节保留；改为公开时再剥离。缩放副本按 JPEG 方向绘制，与浏览器一致。

最长边超过 1280px 的图另有该尺寸的 `medium` 副本，用于预览与 API 客户端构建响应式图（`medium_url`）。无 WebP 输出：编码 WebP 需 cgo，图像处理为纯 Go。

库搜索框（与编辑器选择器）匹配文件名或 alt 开头，或引用它的记录标题开头；`#12` 或 `media:12` 找该文件，URL 找所服务的文件。Postgres 上 name、alt、usage-title 列有 pg_trgm 索引（`schemautil.SearchIndex`；其他地方为普通索引；Postgres 无法创建扩展时带警告仍用普通索引），数十万文件搜索仍毫秒级。MySQL/MariaDB 排序规则已忽略大小写，通过匹配派生表查普通索引。库存储总量缓存一分钟，文件或副本存/换/删时失效。图在生成副本时记录宽高。选择器还可只显示当前用户上传（`mine=1`）、未使用文件、或正文引用的文件（`ids=`）；卡片显示大小、尺寸、文件夹、上传时间与上传者，便于区分同名文件。`kind=image_no_alt` 列出仍无 alt 的图（配 `used=1` 为读者已见的），选择器会标记它们。

上传可带 alt（`alt`）。Markdown 编辑器对名称无意义的粘贴/拖入图（如 `image.png` 或截图工具名）使用记录标题（`imageTitle`）：命名为 `title-YYYYMMDD-HHMMSS` 并以标题为 alt。

文章 API 在 `images` 中列出正文中的图（按解析后正文中的 URL），含 `width`、`height`，图有 medium 副本且未水印时有 `srcset` 如 `…/medium.jpg 1280w, …/full.jpg 1600w`，读者可渲染 `<img width height srcset loading="lazy">` 避免布局跳动。

API 还会把正文无自有 alt 的库图设为文件当前 alt：空 alt 或编辑器填入的文件名。正文中的 alt 保留，故库中后加的 alt 会传到已展示该图的文章。

列表按列开头匹配用 `queryutil.WhereStartsWith`（文章 title/slug，任务 title），列由 `schemautil.SearchIndex` 索引（已有普通索引的唯一 slug 等用 `TrigramIndex`），数十万行在 Postgres/MySQL 上仍快。

文章可各归一个分类（`category_id`，可选）。分类一层，含名称、位置；持 `articles.categories` 的用户在文章页创建、改名、排序与删除。删分类则文章变为未分类。API 读者在 `/api/v1/article-categories` 列出，用 `?category=<id>` 筛文章。

访客看到的是文章的 `published_at`，并按它从新到旧排列。首次发布时自动记录，之后不变；可在表单或 API 里改成别的时间，但不能是未来。

公告（`modules/announcements`）是工作区自有帖子：置顶优先，每用户有已读标记（`announcement_reads`），发布时按偏好（`announcement.published`）通知所有持 `announcements.view` 的人。应用内通知含短摘要与 `href` 到 `/announcements/{id}`（详情页渲染完整 Markdown 并标已读）。草稿对可创建/更新/删除的用户可见。平台控制台写入 `platform_announcements`（`platform.announcements.*` 权限）；保存已发布项会排队 `Broadcast`，复制到每个 ready 租户（`announcements.platform_id`），后续编辑、置顶与取消发布会更新副本，删除广播则移除。租户可删自己的副本且保持已删；不能编辑。平台广播正文为仅 https 图片链接的 Markdown：拒绝 `media:` 引用，因 media 仅租户侧。特性模块的队列任务列在 `bootstrap.scopedJobs`，因 `jobs` 不可导入它。

文件可改名、设 alt（插入 Markdown 时用）、移入一层文件夹、在公开与私有间切换，单条或批量（最多 100）。使用中的文件不能改私有，否则读者会丢失；批量会跳过并说明。

上传（单次或分块）从临时文件流式写到盘并计算校验和，大文件不全进内存；仅公开图读入以剥离元数据。分块上传每部分对目录列一次表检查最后一片。

可在保留 id 下替换文件内容（`POST /admin/media/{id}/replacement`，或带 `replaces` 的分块上传），所有 `media:{id}` 显示新文件无需改正文。图只能被图替换。新内容用新存储名，旧 URL 失效；副本重建，增长计入存储。

私有文件可用无需登录的链接分享 1 小时至 30 天（`/shared/media/{token}`，限流）。只存 token 哈希，链接只显示一次；可列出与撤销，删文件会撤销。开启查看者水印时，分享图加盖分享者与时间。该水印每次查看相同，故绘制一次存为文件的 `shared` 副本（不与其变体并列）；撤销链接会删文件的分享副本，每日 `prune-media-share-copies` 删已结束链接的副本。

设置 → 图片水印：文本（空则用站点名）、位置与透明度，还可叠加工区 logo（品牌，仅发布戳；查看者戳仍为文字）。另有一项策略：每次查看用查看者姓名、邮箱与时间平铺戳私有图。浏览器对该戳私有缓存五分钟。

- jpeg、png、bmp、webp 与静态 gif 可加盖。webp 输出为 png，因 Go 无法编码 webp。avif、动图 gif 与超过 4000 万像素的图原样提供。
- 旧设置生成的副本保留至文件删除。
- 中文文本设 `WATERMARK_FONT` 为 CJK 字体。Docker 镜像自带文泉驿微米黑。
- 租户 S3 存储配置下两盘为同一 bucket。私有文件仅依赖难猜名称保护，除非 bucket 策略禁止公开读 `media/private/`。勿将整个 bucket 设为公开读。

## 领域事件

模块在模型旁以普通 struct 声明变更（`modules/articles/events.go`），处理器在保存后调用 `events.Publish(r, articles.Created{Article: article})` 一次。`Publish` 在监听器失败时上报而非令请求失败。副作用在监听器，不在处理器：

- 实现 `events.Webhook`（`WebhookEvent()` + `WebhookPayload()`）的事件经 `listeners.DeliverWebhooks` 到订阅端点。加上这两个方法即成为 webhook，无需其他连线。
- 属于特性模块的领域反应（orders/wallet 对 `payments.Paid` 等）放在该模块的 `Module.Listeners`；bootstrap 启动时合并。
- 横切基础设施（webhook 投递、欢迎邮件、失败运维通知）留在 `listeners.All`。Laravel 不自动发现监听器，两处都没写的永远不会跑。

测试用 `eventtest.New(client, eventtest.Only(...))` 断言事件，并用 `client.Context()` 直接调监听器。

## 示例：settings

`modules/settings` 是典型的管理端「工作区设置」包：`settings` 键值表、Inertia 编辑表单，以及 `GET`/`PUT /api/v1/settings`，由 `settings.view` / `settings.manage` 保护。编辑者可查看；仅管理员（或被授予 `settings.manage` 的角色）可更新。Demo seed 经 `Module.Demo` 写入默认值。

## 审批

`modules/approvals` 让动用资金的操作必须由两个人完成。默认关闭，由同时拥有 `settings.manage` 和 `security.manage` 的人在**设置 → 审批**中开启，两个控制台各自设置：平台的开关管钱包调账和提现审批，工作区的开关管本工作区的退款。开启时，每种操作至少要有两名启用中的有权限人员；还有待审批的申请时不能关闭。

模块在 `init` 中用 `approvals.RegisterAction` 注册操作（名称、控制台、权限、`Run`），处理器在执行前调用 `approvals.Hold`：返回 true 表示申请已保存，并已通知其他有权限的人。他们在 `/approvals` 处理；申请人只能取消自己的申请，以他人身份登录时不能审批。批准后只执行一次，失败时申请会保留错误，需要重新提交。停在“执行中”的申请是中途被打断的，重新提交前请先核实它做了什么。

## 敏感信息脱敏

`modules/privacy` 隐藏客户手机号、邮箱和银行账号的一部分。三类数据在本工作区的**设置 → 隐私**中各有开关，默认都关闭，由同时拥有 `settings.manage` 和 `security.manage` 的人开启；还可以指定始终显示完整内容的人员（管理员不在名单里也会脱敏）。范围包括会员、客服访客、收款账户和提现申请，控制台与 `/api/v1` 都生效；平台控制台始终能看到完整的提现账户，因为要据此打款。同事自己的邮箱、IP 地址、安全日志以及聊天内容不脱敏。

其他人中，拥有 `privacy.reveal` 的人可以逐条查看完整内容，每次查看都以 `personal_data.revealed` 记入安全日志。API 密钥和令牌只看该权限（scope `privacy:reveal`），没有时只能拿到脱敏后的值，所有者在名单里也一样。搜索已脱敏的字段要输入完整的手机号或邮箱，新的操作日志不再记录已脱敏的手机号或邮箱。

模块按读者的策略（`privacy.For(ctx)`，`/api/v1` 用 `privacy.ForAPI`）脱敏输出，用 `privacy.Register` 注册记录（谁能打开、完整值），页面用 `<SensitiveValue>` 显示。编辑表单里填的是脱敏值，保存时要经过 `privacy.Keep`：没改动的脱敏值会保留原值。

## 退款与钱包

支付核心在 `payment_refunds` 记录退款：`payments.RefundPayment` 对已付支付部分或全额退款，渠道有 `PaymentProvider.Refund` 时经渠道，或调用方声明时作人工记录（系统外退款）。金额与支付相同渠道单位，退款合计达支付金额则支付变为 `refunded`。无退款 API 的渠道拒绝非人工退款而非假装成功。`payments.ReconcilePending` 对截止后仍 pending 的支付向渠道 `Query` 询问，经与回调相同的幂等 `ApplyUpdate` 应用答案。渠道接受为 pending 的退款稍后由其回调结算（`PaymentNotifyResult.Refunds` → `payments.ApplyRefundUpdate`，按 `provider_ref` 查找）。`payments.Statement` 经 `PaymentProvider.Reconcile` 返回渠道自有对账单。退款与对账 pending 支付在管理页 `/admin/payments`（`payments.view`；退款与对账需 `payments.manage`）。

`modules/wallet` 是导入核心的特性模块；bootstrap 与 billing（余额续费）导入它。经 `Module.Listeners` 监听 `payments.Paid`（入账，扣报告手续费）、`payments.PayoutSucceedEvent` 与 `payments.Refunded`（出账）。每笔分录有唯一键（`payment:{id}:paid`、`payout:{id}:succeed`、`refund:{id}`），重放事件不会改变。记录结算时会置 `hooks_due`，全部 `OnPaid` / `OnRefunded` / `OnPayout…` 钩子成功后才清除；`reconcile-pending-payments` 中的 `payments.RetryHooks` 会补跑因报错或中断遗留的钩子，因此钩子必须幂等。退款即使让余额变负也照样出账，因为钱已经退回。渠道始终没有结果的打款会一直冻结对应提现的金额：到渠道后台核实后，运行 `laravel payout:settle <id> succeed|failed`。账户为单币种单渠道单位（`scale`），计数不同的渠道永不混用。Billing 支付是平台的钱而非工作区，跳过。开启多租户时，只有经平台产品收的款（`product_source=platform`）才入钱包：余额能续费套餐、由平台兑付，而工作区用自己凭证收的款从未到过平台。启用了这类收款方式后，充值窗口才提供在线支付。平台运维可打开 `/platform/tenants/{tenant}/wallet`（`wallet.view`）并记入贷或借（`wallet.manage`，必填原因）；分录备注记录操作者，每次调账有独立 `platform-adjust:{uuid}` 键（重试是单独分录，非幂等）。持 `wallet.manage` 的租户可 `POST /admin/wallet/deposits`（币种、scale、整单位金额、可选银行转账参考与备注）或 `POST /admin/wallet/withdrawals`（已有余额账户、不超过余额的金额、平台代付必填收款账户）。行在平台库（`wallet_deposit_requests`、`wallet_withdrawal_requests`）。平台在 `/platform/wallet/deposits` 与 `/platform/wallet/withdrawals` 审核：批准贷/借记租户账本一次，键 `deposit:{id}` / `withdrawal:{id}`；拒绝不动账本；租户可取消自己的 pending 申请。钱包页充值对话框提供在线渠道支付（`/pay`）和/或审核申请；提现始终从已有币种余额选择。