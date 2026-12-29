# 路线图

## 已完成

- 通行密钥登录与密码/社交共用 TOTP 挑战；邮箱验证门控控制台模块与个人 API 令牌；API 配额特性测试；生产 `prodguard`；OpenAPI 单一来源；更丰富的 `make:module` 脚手架
- RBAC 租户控制台：用户、角色、操作日志、服务端过滤菜单
- 声明式进程内模块（`internal/module`），自包含示例（articles、tasks、settings、media、billing、dictionaries）
- 双控制台 + 每租户一库生命周期、备份、租户感知队列
- API 令牌/客户端、作用域、配额、Webhook、计量、通知
- 设置、CSV + 异步导出/导入、Docker Compose、docs/CONTRIBUTING
- TOTP 2FA，默认隐形 ALTCHA 验证码（登录 + 注册；可选 Turnstile/hCaptcha），Stripe 结账/门户/Webhook
- 安全审计日志，按日/事件/邮箱筛选 + CSV 导出
- 登录安全控制台（密码/锁定策略 + IP 白名单）
- 计划即数据（平台 → 计划：名称、Stripe 价格、是否在结账售卖；新计划从现有计划复制）与可编辑权益（平台矩阵 + 租户「我的计划」）
- 社交 / OIDC 登录（`auth/social` + 可选自定义 OIDC 环境变量）
- OpenAPI 3 覆盖已挂载的 `/api/v1` 路由（`handlers/openapi/openapi.yaml`）
- WebAuthn / 通行密钥（个人资料注册、登录页登录）
- 发布质量：`VERSION`、`upgrade:check`、CI 迁移+Seed 冒烟、标签发布工作流
- 异步操作日志导出遵循 `day`/`tz` 筛选
- 模拟横幅 + 退出；创建后编辑租户名称/域名
- `make:module` 脚手架 CLI，可带字段（`--fields`）生成迁移、模型、规则、列表筛选、CSV 导出、API 路由、页面、翻译与特性测试；Webhook/API 客户端密钥轮换
- 排队安全日志导出；可配置日志保留；可编辑 API 配额
- 平台：重定向已挂起租户的数据库、计划试用/到期日、失败操作全历史重试、租户备注与标签、跨租户 API 用量 Top 10、Stripe 客户链接、数据库探测、租户列表 CSV 导出、租户操作失败告警、计划即将结束筛选与提醒
- 计划功能门控由模块声明（`Module.Features`）隐藏菜单并阻断路由；计划限制、API 作用域与通知事件也由模块声明（`Module.Limits`、`Module.APIScopes`、`Console.Notifications`）；列表空状态辅助；字典项操作经 `RecordActions`
- 持久化工作流示例（`demo.ping`）+ `workflow:demo` 命令与工作流表迁移
- 每租户 S3/MinIO 盘（平台配置、加密；`migrate_storage` 复制共享盘对象）
- 部门（树形；每用户一个）与角色数据范围（全部 / 本部门及下级 / 本部门 / 本人），经 `authz.Visible` 作用于用户、文章与任务
- 插件一行安装/移除：各为包（`plugins/<name>`）+ 应用模块（`modules/feishu`、`modules/smtp`），经 `internal/module` 钩子接入，页面片段与翻译与 Go 代码同在 `modules/<name>`，特性测试在模块旁，lint 禁止应用其余部分直接引用插件名
- Telegram 插件：设置中的团队与运营会话；`TELEGRAM_API_URL` 用于自托管 Bot API 或中继
- 按类型群告警：每条告警带类型（`Console.GroupAlerts`）；飞书 / 钉钉 / 企业微信 / Telegram / SMS 将各类型路由到独立目的地或默认，面向工作区与运营（平台设置）；群告警排队发送
- 共享支付核心（`modules/payments`）与 `Module.PaymentProviders`；Stripe 拆为 `plugins/stripe` + `modules/stripe`；账单结账/门户走核心；统一回调 `/payments/{provider}/notify`（保留旧 `/stripe/webhook`）
- Ocean 支付插件（`plugins/ocean` + `modules/ocean`）：收款、代付、查询、余额、代付确认；与微信 / 支付宝 / Stripe 相同的独立形态（编写打款渠道的参考，未安装）
- 支付凭证 + 产品（平台与租户），平台向租户授予产品（`tenant_payment_products`），租户收款方式，平台银行代码（VN + CNY；Ocean 映射 `VN_*`；国内代付驱动按需加 `CN_*` 映射）；对已启用方式的公开 `/pay` 与 `/api/public/v1/payments/*`

- 微信支付与支付宝：收款、回调、查询、退款；异步退款通知（`payments.ApplyRefundUpdate`）；对账单经 `PaymentProvider.Reconcile` / `payments.Statement` 下载
- 钉钉与企业微信：OAuth 登录 + 签名群机器人
- 公告、工作区 Logo / 水印、Stripe 附加项 / 发票 / 税费
- 计划任务页；`/healthz` `/readyz` `/metrics`；Sentry + OTEL；可发现通行密钥
- 短信（阿里云 / 腾讯云 / Twilio）：网关 + 登录/重置开关与告警号码在设置；登录与重置验证码、告警
- 访客订单（控制台列表游标分页；匹配数延迟，首页计数后同筛选后续页复用）；账单续费经支付产品；退款管理 + 钱包流水（仅确认退款扣款）
- 阿里云 OSS / 腾讯云 COS 盘；Reverb 文档；CSV 导出/导入进度经 `events.CsvJobUpdated`（live 属性 + 轮询回退；广播关闭也安全）；`openapi:sdk`；`plugin:install` / `remove` / `sign` / `verify` 及可选签名校验
- 对账匹配 UI（`/admin/payments/statements`）：下载渠道日账单并将行与本地支付/退款配对（已匹配 / 金额或状态不一致 / 仅渠道 / 仅本地）
- 每日自动对账：按工作区开启，默认关闭，差异提醒到人和群（`match-daily-statements`）
- 静态插件目录（[plugins-catalog.md](plugins-catalog.md)）；无托管市场 / 公开 SDK
- 租户会员管理 MVP（`modules/members`）：CRUD 姓名 / 手机 / 邮箱 / 备注 / 状态；计划功能 + 记录上限；尚无访客登录
- 平台手动调整租户钱包（`/platform/tenants/{id}/wallet`）：带必填原因的加款/扣款；日常充值仍走支付渠道
- 租户充值申请（平台库 `wallet_deposit_requests`）：租户提交金额 + 可选银行参考号；平台批准（加款一次）或拒绝；不造假支付行
- 租户提现申请（`wallet_withdrawal_requests`）：选择已有余额币种；平台批准（扣款一次、校验余额）或拒绝；钱包充值对话框统一在线支付与人工审核
- 钱包申请可附租户媒体凭证；平台审核可打开附件并按租户代码前缀筛选。批准仍为纯账本操作。
- 租户代付银行账户：保存收款信息与每币种默认；每笔提现保留当时副本，即使账户后续变更。
- USDT-TRC20 与 USDT-ERC20 账本币种：充值交易哈希与提现地址，无链上确认或链上代付。
- 钱包 + 支付产品最小/最大：审核类充提使用工作区每币种与精度限制；渠道收付使用其产品限制。
- 租户 schema 币种：`schema_version` 指纹、列表/详情迁移状态、仪表盘待迁移计数、`tenants:status`
- 提现批准并代付：平台批准时可选代付产品在扣账本前创建渠道代付（加密货币仍仅账本）
- 平台与租户设置中多 SMTP 池（轮询 / 故障转移，host+port+username 去重）；`MAIL_MAILER` / `SMTP_*` 仍为安装邮件驱动；各层分离（不跨层合并）
- 访客会员登录：管理员为会员设邮箱 + 密码；租户主机上公开 `/members/login` 与 `/members/account`（模块会话，非 `users` / `auth.Session`）；验证码 + 登录限流；账户名/密码自助；改密（管理员或本人）经密码指纹使其他设备会话失效
- 会员忘记/重置密码（邮件链接）；会员登录成功/失败记入安全日志（`via=member`）；订单 `member_id` + 登录后 `/members/orders` 与账户购买列表；`reconcile-pending-payments` 计划任务（每五分钟）
- 会员邮箱自助注册（`/members/register`），账户/订单前需验证链接；管理员创建的会员仍为可信/已验证
- 已登录浏览器（`user_sessions`）：个人资料与用户页列出各浏览器 IP 与最后活动并可单独登出；适用于 redis 会话与记住我恢复；Webhook 端点可发送签名测试事件
- 新浏览器登录告警：`known_device` Cookie（按用户在 `known_devices` 存哈希）区分账户曾用与未用浏览器；在其他浏览器登录记 `login.new_device` 并通知所有者。登出该浏览器或处处登出会遗忘。尚无 GeoIP / 国家检查

## 下一步

按优先级排序。市场：全球、CN（大陆）、intl（海外）。规模：S ≈ 1–2 天，M ≈ 3–5 天，L ≈ 1–2 周或更长。

会员 App（先用一个租户的 App 在真机上测通登录、付款与通知，再开始）：

- 租户申请打包（全球，M）：租户在自己的控制台填写 App 资料并申请；首次由平台审核，之后自行打包更新，有每日次数上限；安装包在同一页下载，签名密钥只由平台保管。作为计划功能（`Module.Features`）按计划开通；计划到期后已上架的 App 照常使用，只是不能再打包，密钥保留；平台代打包不受计划限制
- App 总览（全球，S）：平台一页列出各租户的 App、版本与打包状态，并可一次全部重新打包，用于壳工程更新后
- 视真机测试结果：微信 App 支付、国内厂商推送通道（CN）；iOS 打包（需要 Mac）

基础：

- 审批流（全球，L）：目前所有申请都只有一步审核。泛化为多步、全部/任一审批人、移交、驳回、催办；模块声明可审批操作（`Module.Approvals`）。钱包调整、退款与提现已需第二人批准（`modules/approvals`）

企业身份：

- SAML SSO（intl，M）：每租户 IdP（Okta、Azure AD、Google Workspace），工作区可选「仅 SSO」
- 从钉钉 / 飞书 / 企业微信同步组织（CN，M）：部门与人员进入部门树，离职禁用；各为独立插件
- SCIM 供应（intl，M）：IdP 驱动创建 / 禁用 / 角色变更；禁用调用 `actions.SignOutEverywhere`
- LDAP / AD 登录（全球，M）：首次登录创建账户的登录提供方

数据保护与合规：

- 字段脱敏与字段权限（全球，M）：`modules/privacy` 已按工作区脱敏客户手机、邮箱与银行账号；待做：按字段的权限，以及有模块存证件号后的证件脱敏
- 个人数据导出与账户注销（intl GDPR，CN PIPL；M）：面向用户与会员；自助 ZIP 导出，冷却期后经匿名化删除
- 审计日志流式与防篡改（intl，M）：将操作与安全日志流到 webhook / syslog / S3；每行带上一行哈希

效率：

- 命令面板记录搜索（全球，S–M）：模块经 `Module.Search` 提供结果，经 `authz.Visible` 过滤
- 岗位（CN，S）：与部门并列；审批步骤可指向岗位
- 定时报告邮件（全球，S）：周/月用量、订单与钱包摘要以 `mails.Letter` 发给工作区管理员
- 按客户需要更多支付插件（Ocean 在该 API 文档化前仍无原生退款）

## 更晚（按需）

- 一账户多工作区（intl SaaS，L）：同一邮箱加入多租户并切换；需跨租户库身份，启动前评估
- 订单数封顶：媒体库已支持数到 10,000（`queryutil.CountUpTo`，显示为「10,000+」）；单租户订单达千万且首页精确 `count(*)` 需数秒时再改订单列表
- 商品目录：仅当租户必须在控制台内开店时再增加商品目录
- 可选 [go-pay/gopay](https://github.com/go-pay/gopay) 作为**新**支付插件内的 HTTP/签名客户端（通联 / 拉卡拉 / 抖音等），当客户需要该渠道；勿把现有微信 / 支付宝 / Stripe / Ocean 重写为 gopay
- 活动（每租户）：管理规则 → 物化 `activity_windows`（秒级）；按时间窗参与；经 Redis `DelayUntil` + 5–10s Sweep 回退开关；一条平台调度项，非每规则 cron/工作流
- 面向第三方应用的 OAuth2 授权服务器：API 客户端与令牌已覆盖当前需求

## 不计划

- 控制台内的监控曲线与历史：服务器监控（维护 → 服务器）只显示当前状态；`/metrics` 已供 Grafana 仪表盘（见 [observability.md](observability.md)）
- 在线表单、报表或仪表盘设计器：体量庞大，与代码优先的自包含模块理念冲突；客户需要时嵌入现有 BI 工具