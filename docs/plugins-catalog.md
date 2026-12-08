# Plugin catalog

Built-in optional integrations. Each is a `plugins/<name>` package plus a `modules/<name>` app module. Install or remove with `laravel plugin:install` / `plugin:remove` (see [plugins.md](plugins.md)). There is no hosted marketplace: this list is the catalog.

Where each knob belongs (platform vs tenant vs env): [plugins.md — Where its settings live](plugins.md#where-its-settings-live).

| Plugin | Kind | What it does | Configure in |
| --- | --- | --- | --- |
| [feishu](../plugins/feishu) | Login + group bot | Feishu / Lark OAuth; signed custom bot alerts | Login security + Settings (bots); `FEISHU_*` login fallback |
| [dingtalk](../plugins/dingtalk) | Login + group bot | DingTalk OAuth; signed robot alerts | Login security + Settings (bots); `DINGTALK_*` login fallback |
| [wecom](../plugins/wecom) | Login + group bot | WeCom QR login; group bot alerts | Login security + Settings (bots); `WECOM_*` login fallback |
| [telegram](../plugins/telegram) | Group bot | Alerts to a Telegram chat | Settings (bots/chats); `TELEGRAM_API_URL` env only |
| [smtp](../plugins/smtp) | Mail | Platform / workspace SMTP pools | Platform + tenant Settings pools; `SMTP_*` single-account fallback |
| [sms](../plugins/sms) | SMS | Aliyun, Tencent, or Twilio; login / reset codes and alerts | Platform Settings = gateway; both consoles = alert phones; `SMS_*` fallback |
| [sentry](../plugins/sentry) | Observability | Errors and error logs to Sentry | Env only: `SENTRY_DSN` (empty = off); traces use `OTEL_*` |
| [stripe](../plugins/stripe) | Payments | Card checkout, portal, invoices, tax | Payments credentials; `STRIPE_*` fallback |
| [wechatpay](../plugins/wechatpay) | Payments | WeChat Pay collect, notify, refund, statements | Payments credentials; `WECHAT_PAY_*` fallback |
| [alipay](../plugins/alipay) | Payments | Alipay collect, notify, refund, statements | Payments credentials; `ALIPAY_*` fallback |
| [ocean](../plugins/ocean) | Payments | Ocean / 海洋支付 collect, payout, query, balance | Payments credentials; `OCEAN_*` fallback |
| [oss](../plugins/oss) | Storage | Aliyun OSS as an S3-compatible disk `oss` | Env only: `ALIYUN_OSS_*` (boot disk) |
| [cos](../plugins/cos) | Storage | Tencent COS as an S3-compatible disk `cos` | Env only: `TENCENT_COS_*` (boot disk) |

Feature modules without a `plugins/` package (articles, tasks, announcements, orders, wallet, …) are listed in [modules.md](modules.md), not here.

To propose a third-party plugin: publish its Go package, ship a signed `PLUGIN.toml`, document review against the checklist in [plugins.md](plugins.md#signing-and-review), and open a PR to add a row to this table. A public SDK / hosted store is out of scope.
