# Plugin catalog

Built-in optional integrations. Each is a `plugins/<name>` package plus a `modules/<name>` app module. Install or remove with `laravel plugin:install` / `plugin:remove` (see [plugins.md](plugins.md)). There is no hosted marketplace: this list is the catalog.

| Plugin | Kind | What it does | Env / notes |
| --- | --- | --- | --- |
| [feishu](../plugins/feishu) | Login + group bot | Feishu / Lark OAuth; signed custom bot alerts | `FEISHU_*` login env; bots in Settings |
| [dingtalk](../plugins/dingtalk) | Login + group bot | DingTalk OAuth; signed robot alerts | `DINGTALK_*` login env; bots in Settings |
| [wecom](../plugins/wecom) | Login + group bot | WeCom QR login; group bot alerts | `WECOM_*` login env; bots in Settings |
| [telegram](../plugins/telegram) | Group bot | Alerts to a Telegram chat | Settings; optional `TELEGRAM_API_URL` |
| [smtp](../plugins/smtp) | Mail | Platform / workspace SMTP pools | Platform Settings (else `SMTP_HOST`); tenant Settings |
| [sms](../plugins/sms) | SMS | Aliyun, Tencent Cloud, or Twilio; login / reset codes and alerts | Settings (else `SMS_*` env fallback) |
| [sentry](../plugins/sentry) | Observability | Errors and error logs to Sentry | `SENTRY_DSN` (empty = off); traces use `OTEL_*` |
| [stripe](../plugins/stripe) | Payments | Card checkout, portal, invoices, tax | `STRIPE_*` |
| [wechatpay](../plugins/wechatpay) | Payments | WeChat Pay collect, notify, refund, statements | `WECHAT_PAY_*` |
| [alipay](../plugins/alipay) | Payments | Alipay collect, notify, refund, statements | `ALIPAY_*` |
| [ocean](../plugins/ocean) | Payments | Ocean / 海洋支付 collect, payout, query, balance | `OCEAN_*` |
| [oss](../plugins/oss) | Storage | Aliyun OSS as an S3-compatible disk `oss` | `ALIYUN_OSS_*` |
| [cos](../plugins/cos) | Storage | Tencent COS as an S3-compatible disk `cos` | `TENCENT_COS_*` |

Feature modules without a `plugins/` package (articles, tasks, announcements, orders, wallet, …) are listed in [modules.md](modules.md), not here.

To propose a third-party plugin: publish its Go package, ship a signed `PLUGIN.toml`, document review against the checklist in [plugins.md](plugins.md#signing-and-review), and open a PR to add a row to this table. A public SDK / hosted store is out of scope.
