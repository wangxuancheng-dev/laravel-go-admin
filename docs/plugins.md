# Plugins

A plugin is an optional integration that only some installs need: a login provider, a notification or SMS channel, a mail or storage driver, a payment provider. Installing one is a `go.mod` entry and one line in `bootstrap/app.go`; removing one is deleting that line and the plugin's directories.

**Catalog:** every built-in plugin is listed in [plugins-catalog.md](plugins-catalog.md) (static directory; no hosted marketplace).

Each plugin is two directories:

| | Where | What it holds | Imports |
| --- | --- | --- | --- |
| Package | `plugins/<name>` | Its own Go module, installed as a framework package (`laravel.Package`, see the framework's `packages.md`): the provider, channel or driver itself, configured from env | `go.laravel.com` only, never `app` |
| App module | `modules/<name>` | Everything on the app's side: workspace settings forms and their stored values, plan features, routes, the app's hooks and its feature tests in Go, beside its page sections (`<page>.tsx`) and translations (`zh.json`), which the pages find through `import.meta.glob` | `app` foundation packages and its own `plugins/<name>`; the `.tsx` files import `@/components/...` |

Only `bootstrap/app.go` imports a plugin's app module, and only that module imports its package. No other app code names a plugin: login, notifications, mail and the settings pages reach plugins through the hooks below. That is what keeps removal down to deleting directories; `go test ./tests/lint` (`TestOnlyAPluginsOwnModuleReachesIt`) fails on an import that breaks the rule, tests included.

Plugins differ from other [modules](modules.md) in what they wrap, not in how they plug in: a business feature with screens of its own (a shop, campaigns) is a plain module with no package.

## Layout

```text
plugins/feishu/                package (own go.mod)
  feishu.go                    New, Register, config, login provider
  login.go                     Redirect/User with a Feishu app chosen per request
  bot.go                       group bot notification channel
  feishu_test.go               tests against a fake provider, with laraveltest
modules/feishu/                app module
  module.go                    Module: Packages, hooks, routes
  bot.go                       the workspace's group bot: setting, form, test send, GroupChannel, Settings section
  login.go                     the workspace's own Feishu app: setting, form, LoginProvider, Login security section
  bot_test.go, login_test.go   feature tests (package feishu_test)
  export_test.go               unexported loaders the tests read
  settings.tsx                 section on Settings (default export)
  login-security.tsx           section on Login security
  zh.json                      its UI strings (zh), merged into the locale
```

A plugin with nothing per workspace (a storage driver read from env, say) still has a `modules/<name>/module.go`, a few lines that list its package, so installing is always the same one line.

The reference plugin is Feishu. Its package shows both kinds of integration a package can add:

- **A login provider** ([feishu.go](../plugins/feishu/feishu.go)): for a Feishu app per workspace (and for platform Login security) the package runs the OAuth flow with credentials passed per request ([login.go](../plugins/feishu/login.go): `feishu.Redirect(r, cfg)`, `feishu.User(r, cfg)`). Day-to-day apps live in Login security only; package tests may pass credentials through `New(configure...)`.
- **A notification channel** ([bot.go](../plugins/feishu/bot.go)): `app.NotificationChannels(BotChannel)`, with a message type (`BotMessage`), a route type (`BotRoute`) and a notifiable interface (`BotNotifiable`).

[plugins/dingtalk](../plugins/dingtalk/dingtalk.go) mirrors Feishu for DingTalk: the same hooks, routes and settings (`dingtalk_bot_*`, `dingtalk_login_*`), and `dingtalk-bot` channel with HMAC-signed webhooks. It differs in two ways. DingTalk's token endpoint takes JSON and answers in camelCase, which the framework's `social.OAuth2` can't speak, so the package registers no social provider and login runs through `dingtalk.Redirect` / `dingtalk.User` (workspace or platform Login security) via `LoginProvider.Workspace` / `Platform`. And trust is by corp ID, which comes from the token response (the `corpid` scope) rather than the profile.

[plugins/wecom](../plugins/wecom/wecom.go) mirrors DingTalk for WeCom (Enterprise WeChat): Settings for bots and login (`wecom_bot_*`, `wecom_login_*`), and the `wecom-bot` channel for group bots (a webhook URL, no signing). WeCom's login isn't OAuth2: the code is traded for a user ID with an access token taken from the app's secret, so the package runs the flow itself (`wecom.Redirect` / `wecom.User`) via `LoginProvider.Workspace` / `Platform`. WeCom emails are typed in by the corporation's administrators, so the package reports one as verified only when `Config.TrustEmail` is set (the module sets it for a saved Login security app).

[plugins/oss](../plugins/oss/oss.go) and [plugins/cos](../plugins/cos/cos.go) are storage plugins for Aliyun OSS and Tencent COS. Both speak S3, so each builds the framework's own S3 disk (`config.S3Disk`) pointed at the provider's S3-compatible endpoint, with no SDK: `ALIYUN_OSS_*` adds the disk `oss`, `TENCENT_COS_*` adds `cos`, and `FILESYSTEM_DISK`, `FILES_DISK` or the tenant backup disk name them. A package's `Register` can't add a disk, because the configuration is final by then, so they use the module hook `Module.Configure`, which `bootstrap` runs from the application's `Configure` option. Native signing and CDN URL authentication are not implemented; `ALIYUN_OSS_URL` / `TENCENT_COS_URL` point public file URLs at a CDN. OSS signs as the region `oss-{region}` against `https://s3.oss-{region}.aliyuncs.com`; neither endpoint has been exercised against the live service from this repository, only against the framework's S3 disk.

[plugins/smtp](../plugins/smtp/smtp.go) adds a third kind:

- **A mail driver**: `app.Mailer("smtp", transport)`, which `MAIL_MAILER=smtp` selects as the **install mailer** (`SMTP_HOST` and friends) when no Settings pool handles the send. Platform and tenant Settings may each store several servers (round-robin / fail-over, dedupe host+port+username); those day-to-day pools are Settings-only and are never merged with each other or with env. A workspace's servers need plan feature `custom_mail`. `plugins/smtp/smtptest` is a fake server for tests, as `mailtest` is for the framework. Removing SMTP leaves the platform with whatever other `MAIL_MAILER` is installed.

[plugins/telegram](../plugins/telegram/chat.go) is the smallest complete example: one notification channel (optional `TELEGRAM_API_URL`), and a module ([modules/telegram](../modules/telegram/chat.go)) with workspace and platform Settings forms, a `GroupChannel`, and nothing else.

[plugins/sentry](../plugins/sentry/sentry.go) is the smallest of all: no workspace settings, only `SENTRY_DSN` read in `Register`, which adds a log handler and an error report hook (`app.LogHandler`, `app.Errors`) and does nothing while the DSN is empty. [modules/sentry](../modules/sentry/module.go) is just its `Packages` line.

[plugins/sms](../plugins/sms/sms.go) adds text messages through Aliyun SMS, Tencent Cloud SMS or Twilio with thin signed HTTP calls (no vendor SDKs). The gateway (driver, credentials, templates, login/reset flags) is saved in platform Settings (or Settings when tenancy is off) only — empty Settings means SMS is off. Changing the gateway needs `security.manage`; alert phone numbers stay under `settings.manage`. Twilio takes free text; Aliyun and Tencent need a signature and approved templates. The package offers `sms.From(ctx).Send`, `sms.Codes`, and the `sms-gateway` notification channel. It is named apart from the framework's own free-text `sms` channel. [modules/sms](../modules/sms/module.go) wires it in three ways:

- **Sign in and reset by code**: login/reset flags come from Settings (`security.manage` saves them with the gateway). The Login and Forgot password pages get a section that texts a code to the number an account verified (Profile; `sms_phones`). A correct code runs `loginflow.AfterCredential`. Routes are `Module.GuestRoutes`.
- **Keys and limits**: every cache and rate-limit key uses `tenancy.Key`, so a code from one workspace never opens another's.
- **Alerts**: a `GroupChannel` — workspace and operators' numbers under Settings (per alert type or default). Alerts are queued like every group alert.

Gateway credentials are always the install's (platform Settings): a workspace chooses only whom to text. Tests fake the gateway with `httpclienttest`.

## Writing the package

- `New(configure ...func(*Config)) *T` returns the package. Read settings from `app.Env()` in `Register`, then apply the configure functions, so code (and tests) can override any setting.
- `Register(app *laravel.Registrar) error` may run more than once: build the same registrations every time and keep no state between calls.
- Return an error from `Register` for a setting that can never work (an unknown region), so the app refuses to start. A missing credential is not an error: the feature is just off.
- Prefix env vars, route names, commands and seeders with the plugin's name (`FEISHU_*`, `feishu.*`).
- Make outbound HTTP calls with `go.laravel.com/httpclient` and log with `slog.*Context`, so they reach the app's fakes and log channels.
- The client redacts query strings and user info from the URLs in its errors, not the path. An API that takes a secret in the path (Telegram's `/bot<token>/`) must scrub it from every error the package returns, since those reach logs, failed jobs and flash messages.
- Never import `app/...`. When the app needs something from a package, the app module adapts it to a hook.

### What goes in the package and what goes in the module

`Register` receives the framework's own `*laravel.Registrar`, unfiltered, so a package can add anything the framework's `packages.md` lists. The framework doesn't know about consoles, workspaces or tenants, though, so a few of those registrations belong in the app module instead:

| Need | Not in the package | Instead |
|---|---|---|
| Console pages, `/api/v1` routes, visitor pages | `app.Web`, `app.API`, `app.Bare`: these skip sign-in, tenancy, permissions, plan quotas and the IP allowlist | The module's `Console.Routes`, `Console.API`, `Console.Public` / `Console.PublicAPI`. Package routes are only for endpoints an outside service calls (an OAuth callback, a webhook) |
| The plugin's own tables | `app.Migrations` | The module's `Console.Migrations`, so every tenant database gets them |
| Cache, rate-limit keys, file paths per workspace | Building them in the package: it can't import `tenancy`, and `go test ./tests/lint` doesn't scan `plugins/`, so nothing catches keys shared across tenants | The module builds them with `tenancy.Key` / `tenancy.FilePath` and passes them to the package |
| A setting each workspace picks | A custom store or driver (`CacheStore`, `SessionStore`, `Mailer`, `QueueConnection`, ...): env such as `CACHE_STORE=vault` selects it for the whole install | A hook such as `WorkspaceMail`, with the package's driver built per call from the workspace's settings |

## Writing the app module

The module lists its package and fills in the hooks it needs. Feishu's ([modules/feishu/module.go](../modules/feishu/module.go)):

```go
var Module = module.Module{
	Name:     "feishu",
	Packages: func() []laravel.Package { return []laravel.Package{feishuplugin.New()} },
	Tenant: module.Console{
		Routes:   routes, // its forms: /settings/feishu-bot, /login-security/feishu
		Sections: []module.Section{botSection, loginSection},
	},
	GroupChannels:  []module.GroupChannel{botChannel},
	LoginProviders: []module.LoginProvider{workspaceLogin},
}
```

`Packages` is a function so each `bootstrap.Options()` call builds new packages, and tests never share one. Inside the module, import the package under an alias (`feishuplugin "plugins/feishu"`), since the two share a name.

### Hooks

The hook types live in [internal/module/hooks.go](../internal/module/hooks.go) and use framework types only, so foundation code depends on no plugin.

| Hook | Read by | Used for |
| --- | --- | --- |
| `Module.Packages` | `bootstrap.Options` | The framework packages to install. Social providers a package registers and has credentials for become login page buttons (`services.New` collects them through the package's `SocialLogins` method). |
| `Module.GroupChannels` | `actions.NotifyWorkspaceGroup` / `NotifyOperatorsGroup` | Team alerts (a plan ending, a failed tenant operation). Each alert has a type, a notification event key the sending module declares in `Console.GroupAlerts`. A `GroupChannel` names its notification channel, loads the workspace's `GroupRoutes` (`Workspace`) and the operators' from platform Settings at send time (`Operators(ctx)` via `tenancy.Platform`), and builds its message (`Message`). `GroupRoutes` holds a `Default` route and one per alert type in `ByAlert`, so each type can go to a group of its own; a nil route posts nothing. An alert goes to every channel that has a route for it, queued: a queue worker posts it and retries a failed post (unless the error is `Permanent()`), so routes and messages must encode to JSON. Unknown alert types are ignored on save (only `GroupAlerts` keys are kept). |
| `Module.LoginProviders` | `handlers/sociallogin` | Logins with an app each workspace configures. A `LoginProvider` lists the provider names it serves and returns the workspace's own app for one (`Workspace`: its redirect and profile), or nil; `Platform` (optional, request-time) runs the platform console's app from Login security for a provider `social.OAuth2` can't serve; `Refused` words the message for a person it turned away. Providers configured only by a framework `SocialProvider` + env need no hook. |
| `Module.Configure` | the application's `Configure` option in `bootstrap/app.go` | Changes the framework's configuration before it is final, such as adding a storage disk (`cfg.Filesystems.Disks["oss"] = ...`). A package's `Register` receives the configuration already final, so a disk can only be added here. |
| `Module.WorkspaceMail` | `mails.Workspace` | Sends a workspace's email through its own SMTP pool, reporting `handled` false when the workspace has none or its plan doesn't allow one; the platform console mailer sends it then, and also takes password reset and verification emails when every workspace server failed. One module at most. |
| `Module.PlatformMail` | `mails.Platform` | Sends through SMTP accounts saved on platform Settings; `handled` false falls through to `MAIL_MAILER` (env `SMTP_HOST` when that mailer is `smtp`). One module at most. |
| `Module.MemberPush` | `members.Push` | Notifications to members' phones, for the services it names (`apns`, `fcm`, `jpush`): whether the workspace has set one up, and sending one message. Answer `module.ErrPushGone` when the phone no longer takes them, so its token is forgotten. At most one module. |
| `Module.PaymentProviders` | `modules/payments` | A payment channel (Checkout, Notify, optional Portal / CustomerURL / PricesURL, Query, Payout, Balance). Register `Name`, optional `AmountScale`, `CredentialFields` (admin form keys: `merchant_sn`, `app_id`, `api_secret`, `gateway`, `private_key`, `platform_public_key`, `serial_no`, …) and `MapCredential` (credential JSON → driver Params); the admin provider dropdown and validation read this list—no core edits to add a channel. The payment core owns records, credentials/products, amount checks and idempotency; `/payments/{name}/notify` is the unified callback (Stripe still accepts `/stripe/webhook`). Notify/apply runs on the **request host DB** (tenant checkout builds tenant callback URLs; Stripe billing stays on `PLATFORM_HOST`). Collect/payout verify and query prefer the product credential stored on the payment row (`product_id` / `product_source` in metadata); merchants are configured in Payments → Credentials only (no env). Stripe is the card reference. **First-party channels** (WeChat, Alipay, Ocean) are each their own plugin + module: HTTP/signing in `plugins/<name>`, one `PaymentProvider` in `modules/<name>`. **SDK kits** (e.g. [gopay](../plugins/gopay/README.md)) are one install that registers **several** `PaymentProvider`s (`paypal`, `apple`, …); provider `Name` values must stay unique across the install. Ocean ([`plugins/ocean`](../plugins/ocean/README.md), [`modules/ocean`](../modules/ocean)) maps unified bank codes (`payments.Banks`) to channel codes; it does not document refund or statement endpoints, so those stay unsupported. |
| `Console.Sections` | Settings, Login security, Profile, and the signed-out Login and Forgot password pages | A `Section` names its page (`"settings"`, `"login-security"`, `"profile"`, `"login"`, `"forgot-password"`) and loads its props, or nil to hide it. The page receives `sections` (`[{module, props}]`) and renders `modules/<module>/<page>.tsx` for each, through `components/module-sections.tsx`. |
| `Module.GuestRoutes` | `routes/web.go`, beside `/login` | Pages and posts for signed-out visitors on either console's host: another way to sign in (SMS code login, reset by SMS code). Signed-in users are sent home and the IP allowlist applies. Rate-limit and captcha them yourself, as `/login` does. |
| `Console.GroupAlerts` | the plugins' Settings forms | The alert types the module posts to group chats in that console; a channel offers a group for each. Declare one here when a module first calls `Notify*Group` with it. |
| `Console.Routes`, `Console.Migrations`, `Module.Features` | as for any module | The plugin's forms, its own tables, and its plan entitlements (`custom_mail` belongs to `modules/smtp`). |

[plugins/wechatpay](../plugins/wechatpay/wechatpay.go) and [plugins/alipay](../plugins/alipay/alipay.go) are the CNY payment channels, built like Stripe: a package that only holds the HTTP client (`go.laravel.com/httpclient`, signing, notification verification; `wechatpaytest` / `alipaytest` sign notifications for tests) and a module ([modules/wechatpay](../modules/wechatpay), [modules/alipay](../modules/alipay)) that registers a `PaymentProvider` with `Checkout`, `Notify`, `Query`, `Refund` and `Reconcile`. They offer collect only (no payout), with `AmountScale` 100: a product's amount is yuan, the payment row and the channel use fen. Merchant secrets live on a payment credential (admin → Payments → Credentials), so `Enabled` is always true and checkout reports a missing merchant. [plugins/ocean](../plugins/ocean) + [modules/ocean](../modules/ocean) is kept as the reference for a channel with payouts, and is not registered in `bootstrap/app.go`; it follows the same split for Ocean / 海洋支付 (collect and payout, `AmountScale` 10000 厘); it has no refund or statement API yet. A `Payout` or `Refund` that knows the channel said no marks its error with `module.RefusedUnless`, which fails it at once. After any other error (a timeout) the money may have moved, so a payout stays in progress until the callback or `PayoutQuery` settles it, and a refund stays pending while `reconcile-pending-payments` sends it again with the same `RefundID`, which the channel must treat as the same refund.

[plugins/gopay](../plugins/gopay) is an **SDK kit**: one `go.mod` wrapping `github.com/go-pay/gopay`, with channel adapters in `plugins/gopay/paypal` and `plugins/gopay/apple`, and [modules/gopay](../modules/gopay) registering `PaymentProvider` names `paypal` and `apple` (credentials and `/payments/{paypal,apple}/notify` per name). Like the first-party channels, merchant secrets are **Payments → Credentials only**. PayPal is Orders v2 collect + webhook + query + refund (`AmountScale` 100). PayPal sends an app's webhooks to one URL only, so a workspace paying through a platform product is settled by `reconcile-pending-payments`, which captures approved orders. Apple is IAP receipt verify/settle (checkout returns params; the client POSTs `receipt` + `payment_id` to notify): the payment product's params must name the App Store product (`{"product_id": "..."}`), and a purchase pays for one payment only, across all workspaces (`apple_transactions` in the platform database). gopay’s WeChat/Alipay clients stay unused — first-party `wechatpay` / `alipay` remain. Another third-party aggregator gets its own `plugins/<kit>` + `modules/<kit>`, not nested under gopay; add a later gopay channel as a new subpackage + one more provider entry.

| | Credential form | Extras | `pay_method` |
| --- | --- | --- | --- |
| WeChat Pay (`wechatpay`) | `merchant_sn` = mch_id, `api_secret` = APIv3 key | `app_id`, `serial_no`, `private_key`, `platform_public_key`, `platform_public_key_id` | `native` (QR, default), `jsapi` (needs `openid` param; returns `params` for WeixinJSBridge), `h5` (redirect) |
| Alipay (`alipay`) | `merchant_sn` = app_id, `api_secret` = app private key, `gateway` | `alipay_public_key`, `seller_id` | `page` (redirect, default), `wap` (redirect), `qr` (precreate → QR) |

Orders are numbered `P<paymentID>T<unix><random>` (the suffix keeps tenants that share one merchant account apart) and that number is the payment's `provider_ref`. The callback is `/payments/{wechatpay,alipay}/notify` on the host that started checkout; WeChat requires https and takes no query string. Notify never trusts a notification until it has checked, in this order: the signature (WeChat's platform public key and APIv3 decryption; Alipay's public key over the form), that it names the merchant or app the payment's credential holds, and that the amount paid equals the payment's amount. WeChat's notification names no merchant before it is decrypted, so notify tries the env merchant and every active WeChat Pay credential in the request's database (and the platform's, with tenancy on). A settled payment ignores later notices. Billing renewal picks these channels through platform products with `scope_use` billing or both (`payments.BillingProducts`); Stripe's subscription path is unchanged. Both channels refund through the core's `Refund` hook with the payment's own credential: WeChat `POST /v3/refund/domestic/refunds` (refund number `R<refundID>-<orderNo>`, so a retry is the same refund; `PROCESSING` stays pending, `CLOSED` / `ABNORMAL` fail the refund) and Alipay `alipay.trade.refund` (`fund_change` `Y` is refunded). Refund notifications and statement download are not implemented; the manual refund stays available for either channel.

Refunds are asynchronous on both channels, and `payments.RefundPayment` records one as `pending` until the channel says otherwise. The same notify URL carries the answer, and the core settles it through `payments.ApplyRefundUpdate` (a `PaymentNotifyResult.Refunds` entry): the refund is found by the `provider_ref` the channel's refund call returned (`R<refundID>-<order number>`, also WeChat's `out_refund_no` and Alipay's `out_request_no`), moves from `pending` to `succeeded` or `failed` once, and the payment follows (a failed refund reopens a payment that pending refunds had closed). An amount that disagrees with the row is refused. WeChat sends `REFUND.SUCCESS`, `REFUND.ABNORMAL` and `REFUND.CLOSED` signed and encrypted like a payment notice; ABNORMAL and CLOSED fail the refund. Alipay has no refund endpoint of its own: with refund notices enabled for the app, the trade notification arrives again carrying `refund_fee`, `gmt_refund` and `out_biz_no` (the refund request number), is verified like any other notice, and never changes the payment's own status. The wallet ledger debits a refund when it is recorded, so a rejected refund is not credited back by the ledger yet.

`payments.Statement` downloads the channel's own statement through `PaymentProvider.Reconcile` for each Beijing-time day from `From` to `To` (at most 31; pass the credential as `Params`, or every active Credentials row is covered). WeChat's `/v3/bill/tradebill` link is fetched with the merchant's signature, only from the API host, and its SHA1 is checked; Alipay's `alipay.data.dataservice.bill.downloadurl.query` link serves a zip of GBK CSVs, read by header rather than file name. Both give collects as `paid` and refunds as `refunded` (WeChat also `pending` / `failed`) under our order and refund numbers, with fees, in fen. A day with no statement is empty, and today's is not ready until the next morning.

`match-daily-statements` (`modules/payments/daily_statement.go`) matches yesterday's statements at 04:00 UTC, one queued job per workspace on `tenant`. It is off until a workspace turns on "Match every day" on its Statements page, covers only channels the workspace has its own active credential for, and alerts holders of `payments.manage` and the team group chat (`payment.statement`) about differences or a failed download.

A storage plugin adds its hook (a media disk driver) when the first one is built. Don't add a hook before a plugin needs it.

### Where its settings live

**Rule:** put day-to-day ops in admin Settings; leave env for install/boot only (disks, DSN, API base URLs, install mailer). Never merge platform Settings with tenant Settings or with env for the same concern.

| Concern | Platform Settings (`/platform/…`) | Tenant Settings (`/admin/settings`, Login security) | Env (install / boot) |
| --- | --- | --- | --- |
| Group bots / chats (Feishu, DingTalk, WeCom, Telegram) | Operators' routes | Workspace's routes | — |
| Social login apps (Feishu, DingTalk, WeCom) | Login security | Login security (plan SSO) | — |
| Telegram Bot API host | — | — | `TELEGRAM_API_URL` only |
| SMS gateway (driver, credentials, templates, login/reset flags) | Settings (or Settings when tenancy is off) | — | — |
| SMS alert phone numbers | Operators' numbers | Workspace's numbers | — |
| SMTP mail servers | Multi-server pool | Multi-server pool (`custom_mail` plan) | `MAIL_MAILER` / `SMTP_*` install mailer (not a day-to-day pool fallback) |
| Payment merchants | Payments → Credentials (products) | — | — (no env; Stripe / WeChat / Alipay / gopay channels alike) |
| Object storage disks (OSS, COS, S3) | — | — | `ALIYUN_OSS_*` / `TENCENT_COS_*` / `AWS_*` (disks register at boot) |
| Observability | — | — | `SENTRY_DSN`, `OTEL_*` |

Keys in Settings are prefixed with the plugin's name (`feishu_bot_webhook`, through `settings.Map` / `settings.PutMany`). One driver, one configuration per console, never one package instance per workspace. Send-time loaders: `GroupChannel.Operators(ctx)`, `PlatformMail`, `sms.SetResolver`.

A plugin that accepts a URL from a settings page must restrict where it sends (`feishu.ValidWebhook` allows only Feishu and Lark hosts), and stores secrets encrypted (`crypt.EncryptString`).

### Frontend

Each `.tsx` file in `modules/<name>/` named after a page (`settings.tsx`, `login-security.tsx`) default-exports the section component, which receives its props spread. UI strings go in `zh.json` (or another registered locale code), English source strings as keys; `lib/i18n` merges any `modules/*/<locale>.json` into that language's dictionary when it loads. Server messages with values use `internal/i18n` keys instead. A plugin carries every string it uses, even one another plugin or `lib/locales/zh.json` also has, so it never edits the app's frontend. `tsconfig.json` and the Tailwind `@source` in `resources/css/app.css` cover `modules/`, so these files are type-checked, linted and styled like the rest.

## Installing

1. Require the module in `go.mod`. A plugin developed in this repository also needs a replace:

   ```text
   require plugins/feishu v0.0.0
   replace plugins/feishu => ./plugins/feishu
   ```

2. Add `feishu.Module` to the module list in `bootstrap/app.go`.
3. Add its variables to `.env.example`, and set them in `.env`.
4. `npm run build`: the pages pick up the sections in `modules/feishu` by themselves.

`laravel plugin:install <name>` does steps 1 and 2 for a plugin whose app module is already in `modules/<name>`: it requires and replaces `plugins/<name>` in `go.mod` (or, with `-require module@version`, requires that published package instead) and adds the import and `<name>.Module` to `bootstrap/app.go`. It is safe to run twice, and it checks the plugin's checksum and signature first, refusing a bad one when `PLUGIN_REQUIRE_SIGNATURE=true` (see [Signing and review](#signing-and-review)). Steps 3 and 4 stay yours: the variables, `go mod tidy` and the frontend build. A plugin from another repository ships its package as a Go module; copy its `modules/<name>` directory into the app, then run the command.

## Removing

A plugin you don't need is off already while its env vars are unset: a package with no credentials registers nothing, and the workspace forms it adds do nothing until someone fills them in. To take it out of the build:

1. Delete `feishu.Module` from `bootstrap/app.go`.
2. Delete its directories: `modules/feishu`, and `plugins/feishu` if it lives in this repository.
3. Drop it from `go.mod`: `go mod edit -droprequire=plugins/feishu -dropreplace=plugins/feishu`, then `go mod tidy`.
4. Delete its variables from `.env.example` and `.env`.
5. `go build ./... && npm run types:check && npm run build`. Nothing else names the plugin, so both pass; a failure means code outside the plugin reached into it, which `go test ./tests/lint` also reports.

`laravel plugin:remove <name>` does steps 1 and 3: it takes `<name>.Module` and its import out of `bootstrap/app.go` and drops the `go.mod` entries. Add `-purge` to also delete `modules/<name>` and `plugins/<name>`; without it they stay on disk, unused.

What a removed plugin stored stays in each database: its settings keys and tables, which nothing reads any more. Migrations are forward-only, so dropping its tables is a new migration of the app's, if you want them gone. Removing SMTP also removes the `smtp` mailer: point `MAIL_MAILER` at another one first.

## Testing

The package tests itself from its own directory (`cd plugins/feishu && go test ./...`; CI runs every `plugins/*`). Build a minimal app with `laraveltest.New(t, laravel.Options{Packages: ...})`, and point external APIs at an `httptest.Server` through the package's config.

The app module's feature tests sit in the module (`modules/feishu/*_test.go`, package `feishu_test`), not in `tests/feature`, so they leave with it; `go test ./...` runs them. They use the helpers `app/tests` shares with `tests/feature` (`tests.Seeded`, `tests.ProvisionAcme`, `tests.Section` for a page section's props…), `FakeSocial` for logins and `plugins/smtp/smtptest` for mail. An `export_test.go` exposes what they need of the module's unexported code.

## Publishing

Both install commands assume the plugin's module is in the repository. A true marketplace, where a plugin lives only in its own repository, needs an SDK: a public Go module holding what plugins import today from `app/internal/module` (the hook types in `hooks.go`, `Module`, `Console`, `Section`) and the foundation packages they use (`settings`, `tenancy`, `authz`, `oplog`). `internal` can't be imported from outside the app, so the extraction is moving those types into that module and having `app/internal/module` alias them. Until then, a plugin's package (`plugins/<name>`) can already be published and required with `-require`, while its app module is copied in. Plugins run in-process with full access, so third-party ones are signed and reviewed before you install them (below).

### Signing and review

A plugin runs in the app's process with its database, secrets and sessions, so a third-party one needs a trust decision this repository can't make for you. `plugin:install` supports a pragmatic check, not a marketplace: the author signs the package, you list the authors' keys, and the install refuses anything else.

A plugin may ship, in `plugins/<name>`:

- `PLUGIN.toml`, flat `key = "value"` lines: `checksum = "sha256:<hex>"`, `signed_by` (the signer's public key in hex, which limits the check to that key, or a publisher label) and optionally `signature`.
- `SIGNATURE` (or `PLUGIN.sig`): the hex ed25519 signature, which wins over `signature` in the manifest.

The checksum covers the package's `go.mod` and its non-test `.go` files (paths and contents, line endings normalised, so a Windows checkout matches); `go.sum`, tests, `testdata` and hidden directories are left out. The signature is over the checksum string, such as `sha256:ab12...`. The app module (`modules/<name>`) and its `.tsx` files are not covered: review them by hand (below).

| Command | Does |
| --- | --- |
| `laravel plugin:sign <name> -key <hex>` | For authors. Signs with an ed25519 private key (a 32-byte seed or a 64-byte key in hex; `PLUGIN_SIGNING_KEY` if no `-key`), writes `SIGNATURE`, sets `checksum` and `signed_by` in `PLUGIN.toml` and leaves its other lines alone, and prints the public key to trust. Sign again after every change. |
| `laravel plugin:verify <name>` | Checks `plugins/<name>` as install would, changes nothing, and prints the checksum. |
| `laravel plugin:install <name>` | Runs the same check first, before it edits `go.mod` or `bootstrap/app.go`. |

Settings, in the environment or `.env` (the commands run before the app boots):

- `PLUGIN_TRUSTED_KEYS`: the ed25519 public keys (64 hex characters each, comma separated) whose signatures you accept.
- `PLUGIN_REQUIRE_SIGNATURE=true`: refuse to install a plugin unless its current checksum carries a valid signature from a trusted key. An unsigned plugin, a checksum with no signature, a changed file, a bad or unknown signature, an empty `PLUGIN_TRUSTED_KEYS` and a published package installed with `-require` (nothing in `plugins/<name>` to check; Go's `go.sum` covers it) are all refused.

Without it, an unsigned plugin installs, a matching checksum is reported as integrity only, and a mismatch or a signature that doesn't verify is printed as a warning. A checksum alone proves the files are the ones the manifest names, not who wrote them, so it never satisfies `PLUGIN_REQUIRE_SIGNATURE`.

Signing says who published the files; it does not say they are safe. Before trusting a key or installing a plugin, review, for the package and the `modules/<name>` directory you copy in:

1. **Source and author.** Whose key is it, and where did you get both the key and the code? Compare the public key through a second channel, not the same repository. Pin the version you reviewed.
2. **Dependencies.** Read its `go.mod` and `go.sum` diff: new modules, `replace` lines pointing outside the repository, `//go:linkname`, `unsafe`, cgo.
3. **Network.** Every outbound call goes through `go.laravel.com/httpclient` to a documented host; no hard-coded endpoints, telemetry or URLs taken from request input without a host allow-list (as `feishu.ValidWebhook`).
4. **Data.** What it reads from `settings`, the workspace's tables or the session, and what it writes or sends out. Secrets stored with `crypt.EncryptString`, never logged; no raw SQL against tables it doesn't own.
5. **Tenancy.** Cache, rate-limit keys and file paths built with `tenancy.Key` / `tenancy.FilePath` in its module; `go test ./tests/lint` passes (it does not scan `plugins/`, so read it).
6. **Surface.** Routes it adds: authentication, permissions, rate limits and captcha on guest routes, CSRF on posts, webhook signature checks; migrations are forward-only and touch only its own tables.
7. **Code execution.** No `os/exec`, plugin loading, `eval`-style template or script engines, writes outside `storage`, or init-time side effects.
8. **Frontend.** `.tsx` files import only `@/components/...`, with no `dangerouslySetInnerHTML` on unescaped input, external scripts or `fetch` to other origins.
9. **Tests and build.** Its tests pass (`cd plugins/<name> && go test ./...`), the app builds, and removal (`plugin:remove -purge`) leaves nothing that names it.
10. **Sign it yourself.** After review, re-sign with your own key (`plugin:sign`) and trust only that key, so a later upstream change fails verification until someone reviews it.

To ship a package from its own repository, move the directory, rename the module to its import path (`github.com/<org>/feishu`), tag a version, and replace the `replace` line with a versioned `require`. The app module and frontend directory stay in the app.
