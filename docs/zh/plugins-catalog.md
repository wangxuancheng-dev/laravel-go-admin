# 插件目录

内置可选集成。每一个都是 `plugins/<name>` 包 + `modules/<name>` 应用模块。用 `laravel plugin:install` / `plugin:remove` 安装或移除（见 [plugins.md](plugins.md)）。没有托管应用市场：本表即目录。

各配置项归属（平台 / 租户 / 环境变量）：[plugins.md — 配置写在哪里](plugins.md#设置存放位置)。

| 插件 | 类型 | 作用 | 配置位置 |
| --- | --- | --- | --- |
| [feishu](../../plugins/feishu) | 登录 + 群机器人 | 飞书 / Lark OAuth；签名自定义机器人告警 | 登录安全 + 设置（机器人） |
| [dingtalk](../../plugins/dingtalk) | 登录 + 群机器人 | 钉钉 OAuth；签名机器人告警 | 登录安全 + 设置（机器人） |
| [wecom](../../plugins/wecom) | 登录 + 群机器人 | 企业微信扫码登录；群机器人告警 | 登录安全 + 设置（机器人） |
| [telegram](../../plugins/telegram) | 群机器人 | 推送到 Telegram 会话 | 设置（机器人/会话）；仅 env：`TELEGRAM_API_URL` |
| [smtp](../../plugins/smtp) | 邮件 | 平台 / 工作区 SMTP 池 | 仅设置中的邮件池；`MAIL_MAILER` / `SMTP_*` = 安装邮件驱动 |
| [sms](../../plugins/sms) | 短信 | 阿里云、腾讯云或 Twilio；登录/重置验证码与告警 | 平台设置 = 网关；两侧控制台 = 告警手机号 |
| [sentry](../../plugins/sentry) | 可观测性 | 错误与错误日志到 Sentry | 仅 env：`SENTRY_DSN`（空 = 关闭）；追踪用 `OTEL_*` |
| [push](../../plugins/push) | 会员 App 推送 | 经 APNs、FCM、极光向会员手机发通知 | 各工作区的设置 |
| [stripe](../../plugins/stripe) | 支付 | 银行卡结账、门户、发票、税费 | 仅支付 → 凭证 |
| [wechatpay](../../plugins/wechatpay) | 支付 | 微信支付收款、回调、退款、对账 | 仅支付 → 凭证 |
| [alipay](../../plugins/alipay) | 支付 | 支付宝收款、回调、退款、对账 | 仅支付 → 凭证 |
| [ocean](../../plugins/ocean) | 支付 | Ocean / 海洋支付收款、代付、查询、余额（编写打款渠道的参考，未安装） | 仅支付 → 凭证 |
| [gopay](../../plugins/gopay) | 支付工具包 | SDK 工具包（`github.com/go-pay/gopay`）：`paypal`、`apple` 等 | 仅支付 → 凭证 |
| [oss](../../plugins/oss) | 存储 | 阿里云 OSS，S3 兼容磁盘 `oss` | 仅 env：`ALIYUN_OSS_*`（启动磁盘） |
| [cos](../../plugins/cos) | 存储 | 腾讯云 COS，S3 兼容磁盘 `cos` | 仅 env：`TENCENT_COS_*`（启动磁盘） |

没有 `plugins/` 包的功能模块（articles、tasks、announcements、orders、wallet …）列在 [modules.md](modules.md)，不在这里。

提议第三方插件：发布 Go 包、附带签名的 `PLUGIN.toml`，按 [plugins.md](plugins.md#签名与审查) 清单评审，并提 PR 往本表加一行。公开 SDK / 托管商店不在范围内。
