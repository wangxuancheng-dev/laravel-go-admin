# Plugin catalog

Built-in optional integrations. Each is a `plugins/<name>` package plus a `modules/<name>` app module. Install or remove with `laravel plugin:install` / `plugin:remove` (see [plugins.md](plugins.md)). There is no hosted marketplace: this list is the catalog.

| Plugin | Kind | What it does | Env / notes |
| --- | --- | --- | --- |
| [feishu](../plugins/feishu) | Login + group bot | Feishu / Lark OAuth; signed custom bot alerts | `FEISHU_*`, workspace Settings / Login security |
| [dingtalk](../plugins/dingtalk) | Login + group bot | DingTalk OAuth; signed robot alerts | `DINGTALK_*` |
| [wecom](../plugins/wecom) | Login + group bot | WeCom QR login; group bot alerts | `WECOM_*` |
| [telegram](../plugins/telegram) | Group bot | Alerts to a Telegram chat | `TELEGRAM_BOT_TOKEN`, `TELEGRAM_CHAT_ID` / `_IDS` |
| [smtp](../plugins/smtp) | Mail | Platform / workspace SMTP pools | Platform Settings (else `SMTP_HOST`); tenant Settings |
| [sms](../plugins/sms) | SMS | Aliyun, Tencent Cloud, or Twilio; login / reset codes and alerts | `SMS_DRIVER`, gateway credentials |
| [sentry](../plugins/sentry) | Observability | Errors and error logs to Sentry | `SENTRY_DSN` (empty = off); traces use `OTEL_*` |
| [stripe](../plugins/stripe) | Payments | Card checkout, portal, invoices, tax | Admin → Payments → Credentials |
| [wechatpay](../plugins/wechatpay) | Payments | WeChat Pay collect, notify, refund, statements | Admin → Payments → Credentials |
| [alipay](../plugins/alipay) | Payments | Alipay collect, notify, refund, statements | Admin → Payments → Credentials |
| [ocean](../plugins/ocean) | Payments | Ocean / 海洋支付 collect, payout, query, balance | Admin → Payments → Credentials |
| [oss](../plugins/oss) | Storage | Aliyun OSS as an S3-compatible disk `oss` | `ALIYUN_OSS_*` |
| [cos](../plugins/cos) | Storage | Tencent COS as an S3-compatible disk `cos` | `TENCENT_COS_*` |

Feature modules without a `plugins/` package (articles, tasks, announcements, orders, wallet, …) are listed in [modules.md](modules.md), not here.

To propose a third-party plugin: publish its Go package, ship a signed `PLUGIN.toml`, document review against the checklist in [plugins.md](plugins.md#signing-and-review), and open a PR to add a row to this table. A public SDK / hosted store is out of scope.
