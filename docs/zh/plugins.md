# 插件

插件是仅部分安装需要的可选集成：登录提供方、通知或短信通道、邮件或存储驱动、支付提供方。安装即在 `go.mod` 增加一项并在 `bootstrap/app.go` 加一行；移除即删该行与插件目录。

**目录：** 所有内置插件列于 [plugins-catalog.md](plugins-catalog.md)（静态目录；无托管市场）。

每个插件是两个目录：

| | 位置 | 内容 | 导入 |
| --- | --- | --- | --- |
| 包 | `plugins/<name>` | 自有 Go 模块，作为框架包安装（`laravel.Package`，见框架 `packages.md`）：提供方、通道或驱动本身，由 env 配置 | 仅 `go.laravel.com`，永不 `app` |
| 应用模块 | `modules/<name>` | 应用侧一切：工作区设置表单与存储值、计划功能、路由、应用钩子与 Go 特性测试，以及页面片段（`<page>.tsx`）与翻译（`zh.json`），页面经 `import.meta.glob` 发现 | `app` 基础包与自有 `plugins/<name>`；`.tsx` 导入 `@/components/...` |

仅 `bootstrap/app.go` 导入插件的应用模块，且仅该模块导入其包。应用其余代码不直接命名插件：登录、通知、邮件与设置页通过下文钩子接触插件。移除因此只需删目录；`go test ./tests/lint`（`TestOnlyAPluginsOwnModuleReachesIt`）会在破坏规则的导入（含测试）时失败。

插件与其他 [modules](modules.md) 的差别在于封装什么，而非如何接入：自有界面的业务功能（店铺、活动）是无包普通模块。

## 布局

```text
plugins/feishu/                包（自有 go.mod）
  feishu.go                    New、Register、配置、登录提供方
  login.go                     按请求选用飞书应用的 Redirect/User
  bot.go                       群机器人通知通道
  feishu_test.go               对假提供方的测试，用 laraveltest
modules/feishu/                应用模块
  module.go                    Module：Packages、钩子、路由
  bot.go                       工作区群机器人：设置、表单、测试发送、GroupChannel、Settings 片段
  login.go                     工作区自有飞书应用：设置、表单、LoginProvider、Login security 片段
  bot_test.go, login_test.go   特性测试（package feishu_test）
  export_test.go               测试读取的未导出加载器
  settings.tsx                 Settings 上的片段（默认导出）
  login-security.tsx           Login security 上的片段
  zh.json                      UI 字符串（zh），合并进语言包
```

无每工作区配置的插件（例如纯 env 存储驱动）仍有 `modules/<name>/module.go` 几行列出包，安装始终同一行。

参考插件是飞书。其包展示包可添加的两类集成：

- **登录提供方**（[feishu.go](../../plugins/feishu/feishu.go)）：每个工作区一个飞书应用（及平台 Login security）时，包用按请求传入的凭证跑 OAuth（[login.go](../../plugins/feishu/login.go)：`feishu.Redirect(r, cfg)`、`feishu.User(r, cfg)`）。日常应用仅在 Login security；包测试可经 `New(configure...)` 传凭证。
- **通知通道**（[bot.go](../../plugins/feishu/bot.go)）：`app.NotificationChannels(BotChannel)`，含消息类型（`BotMessage`）、路由类型（`BotRoute`）与可通知接口（`BotNotifiable`）。

[plugins/dingtalk](../../plugins/dingtalk/dingtalk.go) 镜像飞书适配钉钉：相同钩子、路由与设置（`dingtalk_bot_*`、`dingtalk_login_*`），`dingtalk-bot` 通道带 HMAC 签名 Webhook。两处不同：钉钉 token 端点收 JSON、回 camelCase，框架 `social.OAuth2` 无法处理，故包不注册 social 提供方，登录经 `dingtalk.Redirect` / `dingtalk.User`（工作区或平台 Login security）走 `LoginProvider.Workspace` / `Platform`。信任靠 corp ID，来自 token 响应（`corpid` scope）而非资料。

[plugins/wecom](../../plugins/wecom/wecom.go) 镜像钉钉适配企业微信：设置中的机器人与登录（`wecom_bot_*`、`wecom_login_*`），`wecom-bot` 群机器人通道（Webhook URL，无签名）。企业微信登录不是 OAuth2：用应用 secret 换 access token 再将 code 换 user ID，包自行跑流程（`wecom.Redirect` / `wecom.User`）经 `LoginProvider.Workspace` / `Platform`。企业微信邮箱由企业管理员录入，故包仅在 `Config.TrustEmail` 时报告已验证（模块为已保存 Login security 应用设置）。

[plugins/oss](../../plugins/oss/oss.go) 与 [plugins/cos](../../plugins/cos/cos.go) 为阿里云 OSS 与腾讯云 COS 存储插件。二者兼容 S3，各自用框架 S3 盘（`config.S3Disk`）指向提供商 S3 兼容端点，无 SDK：`ALIYUN_OSS_*` 添加盘 `oss`，`TENCENT_COS_*` 添加 `cos`，`FILESYSTEM_DISK`、`FILES_DISK` 或租户备份盘名引用。包的 `Register` 无法加盘（彼时配置已定），故用模块钩子 `Module.Configure`，由 `bootstrap` 从应用 `Configure` 选项执行。未实现原生签名与 CDN URL 鉴权；`ALIYUN_OSS_URL` / `TENCENT_COS_URL` 将公网文件 URL 指向 CDN。OSS 以区域 `oss-{region}` 对 `https://s3.oss-{region}.aliyuncs.com` 签名；本仓库未对线上服务实测，仅对框架 S3 盘。

[plugins/smtp](../../plugins/smtp/smtp.go) 添加第三类：

- **邮件驱动**：`app.Mailer("smtp", transport)`，`MAIL_MAILER=smtp` 在无 Settings 池处理发送时选为**安装邮件器**（`SMTP_HOST` 等）。平台与租户 Settings 可各存多台服务器（轮询/故障转移，host+port+username 去重）；这些日常池仅 Settings，彼此及与 env 不合并。工作区服务器需计划功能 `custom_mail`。`plugins/smtp/smtptest` 为测试假服务器，如同框架的 `mailtest`。移除 SMTP 后平台靠其他 `MAIL_MAILER`。

[plugins/telegram](../../plugins/telegram/chat.go) 是最小完整示例：一条通知通道（可选 `TELEGRAM_API_URL`），模块（[modules/telegram](../../modules/telegram/chat.go)）含工作区与平台 Settings 表单、`GroupChannel`，无他。

[plugins/sentry](../../plugins/sentry/sentry.go) 最小：无工作区设置，仅在 `Register` 读 `SENTRY_DSN`，添加日志处理器与错误上报钩子（`app.LogHandler`、`app.Errors`），DSN 空时无操作。[modules/sentry](../../modules/sentry/module.go) 仅 `Packages` 一行。

[plugins/sms](../../plugins/sms/sms.go) 经阿里云短信、腾讯云短信或 Twilio 发短信，薄签名 HTTP（无厂商 SDK）。网关（驱动、凭证、模板、登录/重置开关）仅保存在平台 Settings（关闭多租户时即 Settings）——空 Settings 即短信关闭。改网关需 `security.manage`；告警手机号仍在 `settings.manage`。Twilio 自由文本；阿里云与腾讯云需签名与过审模板。包提供 `sms.From(ctx).Send`、`sms.Codes` 与 `sms-gateway` 通知通道，与框架自有自由文本 `sms` 通道区分命名。[modules/sms](../../modules/sms/module.go) 三方面接入：

- **验证码登录与重置**：登录/重置开关来自 Settings（`security.manage` 与网关一同保存）。Login 与 Forgot password 页增加片段，向账户已验证号码发码（Profile；`sms_phones`）。正确码走 `loginflow.AfterCredential`。路由在 `Module.GuestRoutes`。
- **键与限制**：所有缓存与限流键用 `tenancy.Key`，一工作区的码不能开另一工作区。
- **告警**：`GroupChannel`——Settings 中工作区与运营号码（按告警类型或默认）。告警与其他群告警一样排队。

网关凭证始终是安装级（平台 Settings）：工作区只选发给谁。测试用 `httpclienttest` 伪造网关。

## 编写包

- `New(configure ...func(*Config)) *T` 返回包。在 `Register` 从 `app.Env()` 读设置，再应用 configure，代码与测试可覆盖任意设置。
- `Register(app *laravel.Registrar) error` 可能多次调用：每次相同注册，调用间无状态。
- 对永不生效的设置从 `Register` 返回错误（未知区域），应用拒绝启动。缺凭证不是错误：功能只是关闭。
- env 变量、路由名、命令与 seed 加插件名前缀（`FEISHU_*`、`feishu.*`）。
- 出站 HTTP 用 `go.laravel.com/httpclient`，日志用 `slog.*Context`，以进入应用伪造与日志通道。
- 客户端会从错误 URL 中脱敏查询串与用户信息，不脱敏路径。密钥在路径的 API（Telegram `/bot<token>/`）须在包返回的每个错误中擦除 token，因其会进日志、失败任务与 flash。
- 永不导入 `app/...`。应用需要包能力时由应用模块适配到钩子。

### 什么放在包、什么放在模块

`Register` 收到框架未过滤的 `*laravel.Registrar`，包可加 `packages.md` 所列一切。框架不知控制台、工作区、租户，故部分注册应在应用模块：

| 需求 | 不在包内 | 改为 |
|---|---|---|
| 控制台页面、`/api/v1`、访客页 | `app.Web`、`app.API`、`app.Bare`：跳过登录、多租户、权限、计划配额与 IP 白名单 | 模块 `Console.Routes`、`Console.API`、`Console.Public` / `Console.PublicAPI`。包路由仅给外部服务调用的端点（OAuth 回调、Webhook） |
| 插件自有表 | `app.Migrations` | 模块 `Console.Migrations`，每个租户库都有 |
| 每工作区缓存、限流键、文件路径 | 在包内构建：不能导入 `tenancy`，且 `go test ./tests/lint` 不扫 `plugins/` | 模块用 `tenancy.Key` / `tenancy.FilePath` 构建并传入包 |
| 每工作区选择的设置 | 自定义存储或驱动（`CacheStore`、`SessionStore`、`Mailer`、`QueueConnection`…）：env 如 `CACHE_STORE=vault` 为整机选择 | `WorkspaceMail` 等钩子，每次调用从工作区设置构建驱动 |

## 编写应用模块

模块列出包并填充所需钩子。飞书（[modules/feishu/module.go](../../modules/feishu/module.go)）：

```go
var Module = module.Module{
	Name:     "feishu",
	Packages: func() []laravel.Package { return []laravel.Package{feishuplugin.New()} },
	Tenant: module.Console{
		Routes:   routes, // 表单：/settings/feishu-bot、/login-security/feishu
		Sections: []module.Section{botSection, loginSection},
	},
	GroupChannels:  []module.GroupChannel{botChannel},
	LoginProviders: []module.LoginProvider{workspaceLogin},
}
```

`Packages` 为函数，使每次 `bootstrap.Options()` 构建新包，测试不共享实例。模块内用别名导入包（`feishuplugin "plugins/feishu"`），因同名。

### 钩子

钩子类型在 [internal/module/hooks.go](../../internal/module/hooks.go)，仅用框架类型，基础代码不依赖任何插件。

| 钩子 | 读取方 | 用途 |
| --- | --- | --- |
| `Module.Packages` | `bootstrap.Options` | 要安装的框架包。包注册且具备凭证的 social 提供方成为登录页按钮（`services.New` 经包 `SocialLogins` 收集）。 |
| `Module.GroupChannels` | `actions.NotifyWorkspaceGroup` / `NotifyOperatorsGroup` | 团队告警（计划到期、租户操作失败等）。每条告警有类型，发送模块在 `Console.GroupAlerts` 声明通知事件键。`GroupChannel` 命名通知通道，发送时加载工作区 `GroupRoutes`（`Workspace`）与平台 Settings 中运营的（`Operators(ctx)` 经 `tenancy.Platform`），并构建消息（`Message`）。`GroupRoutes` 含 `Default` 与 `ByAlert` 中每种类型的路由，类型可进不同群；nil 路由不发。有路由的通道都会收到告警，入队：worker 发送并重试失败（除非 `Permanent()`），路由与消息须可 JSON 编码。未知告警类型保存时忽略（仅保留 `GroupAlerts` 键）。 |
| `Module.LoginProviders` | `handlers/sociallogin` | 每工作区配置应用的登录。`LoginProvider` 列出提供方名，返回工作区应用（`Workspace`：重定向与资料），或 nil；`Platform`（可选，请求时）从 Login security 跑平台控制台应用（`social.OAuth2` 无法服务的提供方）；`Refused` 措辞拒绝原因。仅框架 `SocialProvider` + env 的配置无需钩子。 |
| `Module.Configure` | `bootstrap/app.go` 中应用 `Configure` | 在配置定稿前改框架配置，如加存储盘（`cfg.Filesystems.Disks["oss"] = ...`）。包 `Register` 收到已 final 的配置，盘只能在此添加。 |
| `Module.WorkspaceMail` | `mails.Workspace` | 经工作区自有 SMTP 池发信，`handled` false 表示工作区无池或计划不允许；平台控制台邮件器再发，且当所有工作区服务器失败时也接手密码重置与验证邮件。至多一个模块。 |
| `Module.PlatformMail` | `mails.Platform` | 经平台 Settings 保存的 SMTP 发信；`handled` false 落到 `MAIL_MAILER`（该 mailer 为 `smtp` 时即 env `SMTP_HOST`）。至多一个模块。 |
| `Module.MemberPush` | `members.Push` | 向会员手机推送，对应它声明的服务（`apns`、`fcm`、`jpush`）：工作区是否已配置，以及发送一条消息。手机不再接收时返回 `module.ErrPushGone`，其 token 随即清除。至多一个模块。 |
| `Module.PaymentProviders` | `modules/payments` | 支付渠道（Checkout、Notify、可选 Portal / CustomerURL / PricesURL、Query、Payout、Balance）。注册 `Name`、可选 `AmountScale`、`CredentialFields`（管理表单键：`merchant_sn`、`app_id`、`api_secret`、`gateway`、`private_key`、`platform_public_key`、`serial_no`…）与 `MapCredential`（凭证 JSON → 驱动 Params）；管理提供方下拉与校验读此列表——加渠道无需改核心。支付核心拥有记录、凭证/产品、金额校验与幂等；`/payments/{name}/notify` 为统一回调（Stripe 仍接受 `/stripe/webhook`）。Notify/apply 在**请求主机库**（租户结账建租户回调 URL；Stripe 账单仍在 `PLATFORM_HOST`）。收付校验与查询优先支付行上存的产品凭证（metadata 中 `product_id` / `product_source`）；商户仅在 Payments → Credentials 配置（无 env）。Stripe 为卡参考。**一方渠道**（微信、支付宝、Ocean）各为自有插件+模块：HTTP/签名在 `plugins/<name>`，一个 `PaymentProvider` 在 `modules/<name>`。**SDK 套件**（如 [gopay](../../plugins/gopay/README.md)）一次安装注册多个 `PaymentProvider`（`paypal`、`apple`…）；提供方 `Name` 整机唯一。Ocean（[`plugins/ocean`](../../plugins/ocean/README.md)、[`modules/ocean`](../../modules/ocean)）将统一银行代码（`payments.Banks`）映射为渠道代码；未文档化退款与对账单端点，故不支持。 |
| `Console.Sections` | Settings、Login security、Profile、未登录 Login 与 Forgot password | `Section` 命名页面（`"settings"`、`"login-security"`、`"profile"`、`"login"`、`"forgot-password"`）并加载 props，nil 则隐藏。页面收 `sections`（`[{module, props}]`），经 `components/module-sections.tsx` 渲染 `modules/<module>/<page>.tsx`。 |
| `Module.GuestRoutes` | `routes/web.go`，`/login` 旁 | 任一副机主机上访客未登录页与 POST：另一种登录（短信码、短信重置）。已登录用户回家，适用 IP 白名单。自行限流与验证码，同 `/login`。 |
| `Console.GroupAlerts` | 插件 Settings 表单 | 模块在该控制台发到群聊的告警类型；通道为每种提供一组。模块首次用其调用 `Notify*Group` 时在此声明。 |
| `Console.Routes`、`Console.Migrations`、`Module.Features` | 同任意模块 | 插件表单、自有表、计划权益（`custom_mail` 属 `modules/smtp`）。 |

[plugins/wechatpay](../../plugins/wechatpay/wechatpay.go) 与 [plugins/alipay](../../plugins/alipay/alipay.go) 为 CNY 支付渠道，结构同 Stripe：包仅持 HTTP 客户端（`go.laravel.com/httpclient`、签名、通知校验；`wechatpaytest` / `alipaytest` 为测试签名通知），模块（[modules/wechatpay](../../modules/wechatpay)、[modules/alipay](../../modules/alipay)）注册带 `Checkout`、`Notify`、`Query`、`Refund`、`Reconcile` 的 `PaymentProvider`。仅收款（无代付），`AmountScale` 100：产品金额为元，支付行与渠道用分。商户密钥在支付凭证（管理 → Payments → Credentials），故 `Enabled` 恒 true，结账缺商户会报错。[plugins/ocean](../../plugins/ocean) + [modules/ocean](../../modules/ocean) 仅作为带打款渠道的编写参考，未在 `bootstrap/app.go` 注册；对 Ocean / 海洋支付相同拆分（收付，`AmountScale` 10000 厘）；尚无退款与对账单 API。`Payout` 或 `Refund` 明确知道渠道拒绝时，用 `module.RefusedUnless` 标记错误，立即记为失败。其他错误（如超时）下钱可能已经动了：打款保持处理中，直到回调或 `PayoutQuery` 给出结果；退款保持待处理，由 `reconcile-pending-payments` 用同一 `RefundID` 重新提交，渠道须视为同一笔退款。

[plugins/gopay](../../plugins/gopay) 为 **SDK 套件**：一个 `go.mod` 包装 `github.com/go-pay/gopay`，渠道适配在 `plugins/gopay/paypal` 与 `plugins/gopay/apple`，[modules/gopay](../../modules/gopay) 注册 `paypal`、`apple`（凭证与按名的 `/payments/{paypal,apple}/notify`）。与一方渠道相同，商户密钥**仅** Payments → Credentials。PayPal 为 Orders v2 收款 + Webhook + 查询 + 退款（`AmountScale` 100）。PayPal 一个应用的 Webhook 只发往一个 URL，因此租户使用平台产品收款时，由 `reconcile-pending-payments` 任务扣款已批准的订单并结算。Apple 为 IAP 收据验证/结算（结账返回参数；客户端将 `receipt` + `payment_id` POST 到 notify）：支付产品的参数必须写明 App Store 产品（`{"product_id": "..."}`），且一笔购买只能支付一笔付款，跨租户也一样（记在平台库的 `apple_transactions`）。gopay 的微信/支付宝客户端未用——一方 `wechatpay` / `alipay` 保留。另一家三方聚合需自有 `plugins/<kit>` + `modules/<kit>`，不嵌在 gopay 下；日后 gopay 渠道加新子包 + 一条 provider 项。

| | 凭证表单 | 扩展 | `pay_method` |
| --- | --- | --- | --- |
| 微信支付（`wechatpay`） | `merchant_sn` = 商户号，`api_secret` = APIv3 密钥 | `app_id`、`serial_no`、`private_key`、`platform_public_key`、`platform_public_key_id` | `native`（二维码，默认）、`jsapi`（需 `openid`；返回 WeixinJSBridge 的 `params`）、`h5`（跳转） |
| 支付宝（`alipay`） | `merchant_sn` = app_id，`api_secret` = 应用私钥，`gateway` | `alipay_public_key`、`seller_id` | `page`（跳转，默认）、`wap`（跳转）、`qr`（预创建 → 二维码） |

订单编号 `P<paymentID>T<unix><随机串>`（后缀区分共用商户号的租户），亦为支付 `provider_ref`。回调为发起结账主机上的 `/payments/{wechatpay,alipay}/notify`；微信要求 https 且无查询串。通知在校验前不信任，顺序：签名（微信平台公钥与 APIv3 解密；支付宝公钥验表单）、命名商户/应用与支付凭证一致、实付金额与支付金额一致。微信通知解密前无商户名，notify 会试 env 商户与请求库中每个活跃微信支付凭证（多租户时含平台）。已结算支付忽略后续通知。账单续费经 `scope_use` 为 billing 或 both 的平台产品选这些渠道（`payments.BillingProducts`）；Stripe 订阅路径不变。两渠道经核心 `Refund` 钩子用支付自有凭证退款：微信 `POST /v3/refund/domestic/refunds`（退款单号 `R<refundID>-<orderNo>`，重试为同一退款；`PROCESSING` 保持 pending，`CLOSED` / `ABNORMAL` 失败退款）与支付宝 `alipay.trade.refund`（`fund_change` `Y` 为已退）。未实现退款通知与对账单下载；仍可对两渠道用手动退款。

两渠道退款均异步，`payments.RefundPayment` 记为 `pending` 直至渠道明确。同一 notify URL 回传答案，核心经 `payments.ApplyRefundUpdate`（`PaymentNotifyResult.Refunds` 项）结算：按渠道退款调用返回的 `provider_ref`（`R<refundID>-<订单号>`，亦为微信 `out_refund_no` 与支付宝 `out_request_no`）找退款，一次性 `pending` → `succeeded` / `failed`，支付随之（失败退款会重开被 pending 退款关闭的支付）。与行金额不符拒绝。微信发 `REFUND.SUCCESS`、`REFUND.ABNORMAL`、`REFUND.CLOSED`，签名加密同支付通知；ABNORMAL/CLOSED 使退款失败。支付宝无独立退款端点：应用开启退款通知时，交易通知再次携带 `refund_fee`、`gmt_refund`、`out_biz_no`（退款请求号），校验同其他通知，从不改支付自身状态。钱包流水在记录退款时扣款，故拒绝退款尚未由流水回滚。

`payments.Statement` 经各 `PaymentProvider.Reconcile` 下载渠道自有对账单，北京时区 `From` 至 `To` 每日（最多 31；`Params` 传凭证或覆盖所有活跃 Credentials 行）。微信 `/v3/bill/tradebill` 链用商户签名拉取，仅 API 主机，校验 SHA1；支付宝 `alipay.data.dataservice.bill.downloadurl.query` 链为 GBK CSV zip，按表头读而非文件名。两者以我方订单与退款号给出收款 `paid` 与退款 `refunded`（微信还有 `pending` / `failed`），费用单位为分。无账单日为空，当日账单次晨才就绪。

`match-daily-statements`（`modules/payments/daily_statement.go`）每天 04:00 UTC 核对昨天的对账单，每个工作区在 `tenant` 队列上一个任务。默认关闭，由工作区在「对账单」页开启「每日自动对账」；只核对工作区自有启用凭据的渠道，有差异或下载失败时提醒持有 `payments.manage` 的人和团队群（`payment.statement`）。

首个存储插件在构建时添加对应钩子（媒体盘驱动）。无需求前勿提前加钩子。

### 设置存放位置

**规则：** 日常运维在管理 Settings；env 仅安装/启动（盘、DSN、API 基址、安装邮件器）。同一关切勿合并平台 Settings、租户 Settings 与 env。

| 关切 | 平台 Settings（`/platform/…`） | 租户 Settings（`/admin/settings`、Login security） | Env（安装 / 启动） |
| --- | --- | --- | --- |
| 群机器人/会话（飞书、钉钉、企业微信、Telegram） | 运营路由 | 工作区路由 | — |
| 社交登录应用（飞书、钉钉、企业微信） | Login security | Login security（计划 SSO） | — |
| Telegram Bot API 主机 | — | — | 仅 `TELEGRAM_API_URL` |
| SMS 网关（驱动、凭证、模板、登录/重置开关） | Settings（关闭多租户时即 Settings） | — | — |
| SMS 告警号码 | 运营号码 | 工作区号码 | — |
| SMTP 服务器 | 多服务器池 | 多服务器池（`custom_mail` 计划） | `MAIL_MAILER` / `SMTP_*` 安装邮件器（非日常池回退） |
| 支付商户 | Payments → Credentials（产品） | — | —（无 env；Stripe / 微信 / 支付宝 / gopay 相同） |
| 对象存储盘（OSS、COS、S3） | — | — | `ALIYUN_OSS_*` / `TENCENT_COS_*` / `AWS_*`（启动注册盘） |
| 可观测性 | — | — | `SENTRY_DSN`、`OTEL_*` |

Settings 键加插件名前缀（`feishu_bot_webhook`，经 `settings.Map` / `settings.PutMany`）。一驱动、每控制台一配置，非每工作区一包实例。发送时加载：`GroupChannel.Operators(ctx)`、`PlatformMail`、`sms.SetResolver`。

接受设置页 URL 的插件须限制出站目标（`feishu.ValidWebhook` 仅允许飞书与 Lark 主机），密钥用 `crypt.EncryptString` 加密存储。

### 前端

`modules/<name>/` 中按页面命名的 `.tsx`（`settings.tsx`、`login-security.tsx`）默认导出片段组件，props 展开传入。UI 字符串在 `zh.json`（或其他已注册语言代码），英文源字符串作键；`lib/i18n` 加载语言时合并 `modules/*/<locale>.json`。带值的服务端消息用 `internal/i18n` 键。插件携带其用到的每个字符串，即使与应用或其他插件重复，也不改应用前端。`tsconfig.json` 与 `resources/css/app.css` 中 Tailwind `@source` 覆盖 `modules/`，这些文件与余下部分同样类型检查、lint 与样式。

## 安装

1. 在 `go.mod` require 模块。本仓库开发的插件还需 replace：

   ```text
   require plugins/feishu v0.0.0
   replace plugins/feishu => ./plugins/feishu
   ```

2. 在 `bootstrap/app.go` 模块列表加 `feishu.Module`。
3. 将变量加入 `.env.example` 并在 `.env` 设置。
4. `npm run build`：页面自动拾取 `modules/feishu` 中的片段。

`laravel plugin:install <name>` 对已在 `modules/<name>` 的插件执行步骤 1 与 2：在 `go.mod` require 并 replace `plugins/<name>`（或 `-require module@version` 则 require 已发布包），并加 import 与 `<name>.Module` 到 `bootstrap/app.go`。可重复运行；先校验插件 checksum 与签名，`PLUGIN_REQUIRE_SIGNATURE=true` 时拒绝坏的（见[签名与审查](#签名与审查)）。步骤 3、4 仍须你完成：变量、`go mod tidy`、前端构建。他库插件将包作为 Go 模块发布；将其 `modules/<name>` 拷入应用后运行命令。

## 移除

不需要的插件在 env 未设时已关闭：无凭证的包不注册，其工作区表单填空前无效果。要从构建移除：

1. 从 `bootstrap/app.go` 删除 `feishu.Module`。
2. 删目录：`modules/feishu`，本仓库内则还有 `plugins/feishu`。
3. 从 `go.mod` 移除：`go mod edit -droprequire=plugins/feishu -dropreplace=plugins/feishu`，再 `go mod tidy`。
4. 从 `.env.example` 与 `.env` 删变量。
5. `go build ./... && npm run types:check && npm run build`。应用其余不命名插件，应通过；失败表示插件外代码引用它，`go test ./tests/lint` 也会报。

`laravel plugin:remove <name>` 执行步骤 1 与 3：从 `bootstrap/app.go` 去掉 `<name>.Module` 与 import，并 drop `go.mod` 项。加 `-purge` 同时删 `modules/<name>` 与 `plugins/<name>`；不加则留磁盘不用。

已移除插件在各库存的设置键与表仍在，无人再读。迁移只向前，要删表须应用自有新迁移。移除 SMTP 也移除 `smtp` 邮件器：先将 `MAIL_MAILER` 指向其他。

## 测试

包在自有目录自测（`cd plugins/feishu && go test ./...`；CI 跑每个 `plugins/*`）。用 `laraveltest.New(t, laravel.Options{Packages: ...})` 建最小应用，经包 config 将外部 API 指到 `httptest.Server`。

应用模块特性测试在模块内（`modules/feishu/*_test.go`，package `feishu_test`），不在 `tests/feature`，随模块离开；`go test ./...` 会跑。用 `app/tests` 与 `tests/feature` 共享的辅助（`tests.Seeded`、`tests.ProvisionAcme`、`tests.Section`…）、`FakeSocial` 登录、`plugins/smtp/smtptest` 邮件。`export_test.go` 暴露测试需要的未导出代码。

## 发布

两条安装命令假设插件模块在仓库内。真市场（插件仅在自己仓库）需要 SDK：公共 Go 模块持有插件今日从 `app/internal/module` 导入的内容（`hooks.go` 钩子类型、`Module`、`Console`、`Section`）及所用基础包（`settings`、`tenancy`、`authz`、`oplog`）。`internal` 不能被外部导入，提取即将这些类型移到该模块并让 `app/internal/module` 别名。在此前，插件包（`plugins/<name>`）可发布并用 `-require`，应用模块拷入。插件进程内运行、权限极大，故三方插件安装前签名与审查（下）。

### 签名与审查

插件在应用进程内运行，拥有数据库、密钥与会话，本仓库无法替你做信任决策。`plugin:install` 支持务实检查而非市场：作者签名包，你列出作者公钥，安装拒绝其他。

插件可在 `plugins/<name>` 附带：

- `PLUGIN.toml`，扁平 `key = "value"`：`checksum = "sha256:<hex>"`、`signed_by`（签名者公钥十六进制，将检查限于此钥，或发布者标签）、可选 `signature`。
- `SIGNATURE`（或 `PLUGIN.sig`）：ed25519 签名十六进制，优先于 manifest 中 `signature`。

checksum 覆盖包 `go.mod` 与非测试 `.go` 文件（路径与内容，行尾规范化，Windows 检出一致）；不含 `go.sum`、测试、`testdata`、隐藏目录。签名覆盖 checksum 字符串如 `sha256:ab12...`。应用模块（`modules/<name>`）与其 `.tsx` **不**在覆盖范围：须人工审查（下）。

| 命令 | 作用 |
| --- | --- |
| `laravel plugin:sign <name> -key <hex>` | 作者用 ed25519 私钥签名（32 字节种子或 64 字节钥十六进制；无 `-key` 用 `PLUGIN_SIGNING_KEY`），写 `SIGNATURE`、在 `PLUGIN.toml` 设 `checksum` 与 `signed_by` 并保留其他行，打印要信任的公钥。每次改动后重签。 |
| `laravel plugin:verify <name>` | 与安装相同方式检查 `plugins/<name>`，不改文件，打印 checksum。 |
| `laravel plugin:install <name>` | 在改 `go.mod` 或 `bootstrap/app.go` **之前**跑相同检查。 |

设置在环境或 `.env`（命令在应用启动前运行）：

- `PLUGIN_TRUSTED_KEYS`：接受的 ed25519 公钥（各 64 位十六进制，逗号分隔）。
- `PLUGIN_REQUIRE_SIGNATURE=true`：拒绝安装除非当前 checksum 有可信钥的有效签名。无签名插件、无签名的 checksum、文件变更、坏签名或未知签名、空 `PLUGIN_TRUSTED_KEYS`、以及 `-require` 安装的已发布包（`plugins/<name>` 无可查内容；Go `go.sum` 覆盖）均拒绝。

未设时，无签名插件可安装，匹配 checksum 仅报完整性，不匹配或签名无效打印警告。仅 checksum 证明文件与 manifest 一致，不证明作者，故永不满足 `PLUGIN_REQUIRE_SIGNATURE`。

签名说明谁发布文件，不说明安全。信任钥或安装前请审查包与你拷入的 `modules/<name>`：

1. **来源与作者。** 谁的钥？从哪得到钥与代码？经第二渠道核对公钥，非同一仓库。钉住审查过的版本。
2. **依赖。** 读 `go.mod` 与 `go.sum` diff：新模块、指向库外的 `replace`、`//go:linkname`、`unsafe`、cgo。
3. **网络。** 出站均经 `go.laravel.com/httpclient` 到文档主机；无硬编码端点、遥测或未校验主机 allow-list 的请求输入 URL（如 `feishu.ValidWebhook`）。
4. **数据。** 从 `settings`、工作区表或会话读什么，写出或发出什么。密钥 `crypt.EncryptString` 存储，勿打日志；不对非自有表裸 SQL。
5. **多租户。** 模块内缓存、限流键、路径用 `tenancy.Key` / `tenancy.FilePath`；`go test ./tests/lint` 通过（不扫 `plugins/`，仍须阅读）。
6. **表面。** 新增路由：认证、权限、访客路由限流与验证码、POST 的 CSRF、Webhook 签名校验；迁移只向前且仅触自有表。
7. **代码执行。** 无 `os/exec`、插件加载、eval 式模板/脚本引擎、`storage` 外写入或 init 副作用。
8. **前端。** `.tsx` 仅导入 `@/components/...`，未转义输入无 `dangerouslySetInnerHTML`，无外部脚本或对他源 `fetch`。
9. **测试与构建。** 测试通过（`cd plugins/<name> && go test ./...`），应用可构建，移除（`plugin:remove -purge`）后无引用。
10. **自行签名。** 审查后用己钥重签（`plugin:sign`）且仅信任己钥，上游日后变更须再审才过验证。

从自有仓库发布包：移目录、模块改名为导入路径（`github.com/<org>/feishu`）、打 tag，用版本化 `require` 替换 `replace`。应用模块与前端目录留在应用内。