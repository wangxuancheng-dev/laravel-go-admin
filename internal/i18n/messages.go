package i18n

import "strings"

// messages is the server catalog. Keys are stable; En doubles as rule.Message
// text and as the stored English form so Localize can rewrite without embedding
// keys on the wire.
var messages = map[string]entry{
	"validation.name_required":             {En: "Name is required.", Zh: "请填写名称。"},
	"validation.name_max":                  {En: "Name must not be greater than 120 characters.", Zh: "名称不能超过 120 个字符。"},
	"validation.email_required":            {En: "Email is required.", Zh: "请填写邮箱。"},
	"validation.email_invalid":             {En: "Enter a valid email.", Zh: "请输入有效邮箱。"},
	"validation.email_max":                 {En: "Email must not be greater than 255 characters.", Zh: "邮箱不能超过 255 个字符。"},
	"validation.password_required":         {En: "Password is required.", Zh: "请填写密码。"},
	"validation.password_confirmed":        {En: "Password confirmation does not match.", Zh: "两次输入的密码不一致。"},
	"validation.password_max":              {En: "Password must not be greater than 255 characters.", Zh: "密码不能超过 255 个字符。"},
	"validation.token_required":            {En: "Token is required.", Zh: "缺少令牌。"},
	"validation.current_password_required": {En: "Current password is required.", Zh: "请填写当前密码。"},
	"validation.captcha_max":               {En: "Captcha token is too long.", Zh: "验证码无效。"},
	"validation.honeypot":                  {En: "This field must be empty.", Zh: "请勿填写该字段。"},
	"validation.password_min":              {En: "The password must be at least {min} characters.", Zh: "密码至少需要 {min} 个字符。"},
	"validation.password_breached":         {En: "This password has appeared in a data breach. Please choose another.", Zh: "该密码曾出现在数据泄露中，请换一个。"},
	"validation.email_taken":               {En: "That email is already in use.", Zh: "该邮箱已被使用。"},
	"validation.password_letters":          {En: "The password field must contain at least one letter.", Zh: "密码必须包含至少一个字母。"},
	"validation.password_mixed": {
		En: "The password field must contain at least one uppercase and one lowercase letter.",
		Zh: "密码必须同时包含大写和小写字母。",
	},
	"validation.password_numbers": {En: "The password field must contain at least one number.", Zh: "密码必须包含至少一个数字。"},
	"validation.password_symbols": {En: "The password field must contain at least one symbol.", Zh: "密码必须包含至少一个特殊字符。"},
	"validation.required":         {En: "The {field} field is required.", Zh: "{field}不能为空。"},
	"validation.email":            {En: "The {field} field must be a valid email address.", Zh: "{field}必须是有效的邮箱地址。"},
	"validation.min_chars":        {En: "The {field} field must be at least {min} characters.", Zh: "{field}至少需要 {min} 个字符。"},
	"validation.max_chars":        {En: "The {field} field must not be greater than {max} characters.", Zh: "{field}不能超过 {max} 个字符。"},
	"validation.confirmed":        {En: "The {field} field confirmation does not match.", Zh: "{field}两次输入不一致。"},
	"validation.invalid_selected": {En: "The selected {field} is invalid.", Zh: "所选{field}无效。"},
	"validation.taken":            {En: "The {field} has already been taken.", Zh: "{field}已被占用。"},

	"members.signed_in":          {En: "Signed in.", Zh: "已登录。"},
	"members.signed_out":         {En: "Signed out.", Zh: "已退出。"},
	"members.account_updated":    {En: "Account updated.", Zh: "账户已更新。"},
	"members.credentials":        {En: "These credentials do not match our records.", Zh: "邮箱或密码错误。"},
	"members.login_throttled":    {En: "Too many login attempts. Please try again later.", Zh: "登录尝试过多，请稍后再试。"},
	"members.reset_sent":         {En: "If that email has an account, we've sent it a reset link.", Zh: "如果该邮箱已注册，我们已发送重置链接。"},
	"members.password_reset":     {En: "Your password has been reset.", Zh: "密码已重置。"},
	"members.current_password":   {En: "Enter your current password to change your password.", Zh: "修改密码请先输入当前密码。"},
	"members.register_created":   {En: "Account created. Please verify your email.", Zh: "账户已创建，请验证邮箱。"},
	"members.verify_sent":        {En: "A new verification link has been sent.", Zh: "已发送新的验证链接。"},
	"members.email_verified":     {En: "Your email address has been verified.", Zh: "邮箱已验证。"},
	"members.plan_limit":         {En: "This workspace has reached its plan's members limit.", Zh: "该工作区已达计划会员上限。"},
	"members.mail_throttled":     {En: "Too many email requests from this network. Please try again tomorrow.", Zh: "该网络今日邮件请求过多，请明天再试。"},
	"members.register_throttled": {En: "Too many registration attempts. Please try again later.", Zh: "注册尝试过多，请稍后再试。"},
	"members.reset_throttled":    {En: "Too many reset attempts. Please try again later.", Zh: "重置尝试过多，请稍后再试。"},
	"members.resend_throttled":   {En: "Too many resend attempts. Please try again later.", Zh: "重发次数过多，请稍后再试。"},
	"members.verify_invalid":     {En: "This verification link is invalid.", Zh: "验证链接无效。"},
	"members.reset_invalid":      {En: "This password reset token is invalid.", Zh: "密码重置令牌无效。"},
	"members.order_placed":       {En: "Order placed.", Zh: "订单已创建。"},
	"members.created":            {En: "Member created.", Zh: "会员已创建。"},
	"members.updated":            {En: "Member updated.", Zh: "会员已更新。"},
	"members.deleted":            {En: "Member deleted.", Zh: "会员已删除。"},
	"members.plan_limit_upgrade": {En: "Your plan's limit is reached. Upgrade to add more.", Zh: "已达到套餐上限，升级套餐后可继续添加。"},

	"auth.login_throttled": {En: "Too many login attempts. Please try again later.", Zh: "登录尝试过多，请稍后再试。"},
	"auth.captcha_failed":  {En: "Captcha verification failed.", Zh: "验证码校验失败。"},
	"auth.captcha_unavailable": {
		En: "The captcha couldn't be checked right now. Please try again.",
		Zh: "验证码暂时无法校验，请重试。",
	},
	"auth.credentials": {En: "These credentials do not match our records.", Zh: "邮箱或密码错误。"},

	"users.created":    {En: "User created.", Zh: "用户已创建。"},
	"users.updated":    {En: "User updated.", Zh: "用户已更新。"},
	"users.trashed":    {En: "User moved to trash.", Zh: "用户已移至回收站。"},
	"users.plan_limit": {En: "Your plan's user limit is reached. Upgrade or remove a user first.", Zh: "已达套餐用户上限，请升级套餐或先移除用户。"},

	"articles.created":            {En: "Article created.", Zh: "文章已创建。"},
	"articles.updated":            {En: "Articles updated.", Zh: "文章已更新。"},
	"articles.updated_one":        {En: "Article updated.", Zh: "文章已更新。"},
	"articles.trashed":            {En: "Article moved to trash.", Zh: "文章已移至回收站。"},
	"articles.trashed_bulk":       {En: "Articles moved to trash.", Zh: "文章已批量移至回收站。"},
	"articles.restored":           {En: "Article restored.", Zh: "文章已恢复。"},
	"articles.force_deleted":      {En: "Article permanently deleted.", Zh: "文章已永久删除。"},
	"articles.bulk_none_update":   {En: "No matching articles to update.", Zh: "没有可更新的匹配文章。"},
	"articles.bulk_none_delete":   {En: "No matching articles to delete.", Zh: "没有可删除的匹配文章。"},
	"articles.restore_slug_taken": {En: "Can't restore: that slug is already in use.", Zh: "无法恢复：该标识已被占用。"},
	"articles.category_created":   {En: "Category created.", Zh: "分类已创建。"},
	"articles.category_updated":   {En: "Category updated.", Zh: "分类已更新。"},
	"articles.category_deleted":   {En: "Category deleted. Its articles are now uncategorized.", Zh: "分类已删除，其下文章现为未分类。"},

	"media.already_in_library":         {En: "This file is already in the library.", Zh: "该文件已在媒体库中。"},
	"media.uploaded":                   {En: "File uploaded.", Zh: "文件已上传。"},
	"media.in_use_no_trash":            {En: "This file is still in use and can't be moved to trash.", Zh: "该文件仍在使用中，无法移至回收站。"},
	"media.trashed":                    {En: "File moved to trash.", Zh: "文件已移至回收站。"},
	"media.restored":                   {En: "File restored.", Zh: "文件已恢复。"},
	"media.in_use_no_purge":            {En: "This file is still in use and can't be permanently deleted.", Zh: "该文件仍在使用中，无法永久删除。"},
	"media.force_deleted":              {En: "File permanently deleted.", Zh: "文件已永久删除。"},
	"media.updated":                    {En: "File updated.", Zh: "文件已更新。"},
	"media.replaced":                   {En: "File replaced.", Zh: "文件已替换。"},
	"media.folder_created":             {En: "Folder created.", Zh: "文件夹已创建。"},
	"media.folder_renamed":             {En: "Folder renamed.", Zh: "文件夹已重命名。"},
	"media.folder_deleted":             {En: "Folder deleted. Its files are now in no folder.", Zh: "文件夹已删除，其中文件现为未分组。"},
	"media.bulk_updated":               {En: "Files updated.", Zh: "文件已批量更新。"},
	"media.bulk_trashed":               {En: "Files moved to trash.", Zh: "文件已批量移至回收站。"},
	"media.bulk_restored":              {En: "Files restored.", Zh: "文件已批量恢复。"},
	"media.bulk_force_deleted":         {En: "Files permanently deleted.", Zh: "文件已批量永久删除。"},
	"media.bulk_skipped_in_use_public": {En: "Files in use stay public and were skipped.", Zh: "使用中的文件保持公开，已跳过。"},
	"media.bulk_skipped_in_use":        {En: "Files still in use were skipped.", Zh: "仍在使用中的文件已跳过。"},

	"integrations.test_message_sent": {En: "Test message sent.", Zh: "测试消息已发送。"},
	"feishu.group_saved":             {En: "Feishu group saved.", Zh: "飞书群已保存。"},
	"feishu.webhook_required":        {En: "Save a Feishu group webhook first.", Zh: "请先保存飞书群 Webhook。"},
	"feishu.message_refused":         {En: "Feishu refused the message: {detail}", Zh: "飞书拒绝了这条消息：{detail}"},
	"dingtalk.group_saved":           {En: "DingTalk group saved.", Zh: "钉钉群已保存。"},
	"dingtalk.webhook_required":      {En: "Save a DingTalk group webhook first.", Zh: "请先保存钉钉群 Webhook。"},
	"dingtalk.message_refused":       {En: "DingTalk refused the message: {detail}", Zh: "钉钉拒绝了这条消息：{detail}"},
	"wecom.group_saved":              {En: "WeCom group saved.", Zh: "企业微信群已保存。"},
	"wecom.webhook_required":         {En: "Save a WeCom group webhook first.", Zh: "请先保存企业微信群 Webhook。"},
	"wecom.message_refused":          {En: "WeCom refused the message: {detail}", Zh: "企业微信拒绝了这条消息：{detail}"},

	"auth.grant_role":       {En: "You can't grant the {role} role.", Zh: "你不能授予「{role}」角色。"},
	"auth.grant_permission": {En: "You can't grant a permission you don't have: {permission}.", Zh: "你不能授予自己没有的权限：{permission}。"},
	"auth.log_retention_max": {
		En: "Your plan keeps logs for at most {days} days.",
		Zh: "当前套餐的日志最长保留 {days} 天。",
	},
	"dingtalk.org_untrusted": {
		En: "Your DingTalk organization ({org}) isn't trusted here. Ask an administrator to add it.",
		Zh: "你所在的钉钉企业（{org}）未被信任，请联系管理员添加。",
	},
	"feishu.org_untrusted": {
		En: "Your Feishu organization ({org}) isn't trusted here. Ask an administrator to add it.",
		Zh: "你所在的飞书企业（{org}）未被信任，请联系管理员添加。",
	},
	"sms.gateway_refused":      {En: "The gateway refused the text message: {detail}", Zh: "短信网关拒绝了这条短信：{detail}"},
	"telegram.message_refused": {En: "Telegram refused the message to {chat}: {detail}", Zh: "Telegram 拒绝了发往 {chat} 的消息：{detail}"},

	"notify.plan_ending_title": {En: "Plan ending soon", Zh: "套餐即将到期"},
	"notify.plan_ending_platform_plan": {
		En: "The {plan} plan of {name} ({code}) ends on {date}.",
		Zh: "{name}（{code}）的 {plan} 套餐将于 {date} 到期。",
	},
	"notify.plan_ending_platform_trial": {
		En: "The {plan} trial of {name} ({code}) ends on {date}.",
		Zh: "{name}（{code}）的 {plan} 试用将于 {date} 结束。",
	},
	"notify.plan_ending_tenant_plan": {
		En: "Your {plan} plan ends on {date}. Renew to keep its features.",
		Zh: "你的 {plan} 套餐将于 {date} 到期，请续费以保留相关功能。",
	},
	"notify.plan_ending_tenant_trial": {
		En: "Your {plan} trial ends on {date}. Renew to keep its features.",
		Zh: "你的 {plan} 试用将于 {date} 结束，请续费以保留相关功能。",
	},
	"ops.backup_written":      {En: "Backup {name} written.", Zh: "已写入备份 {name}。"},
	"ops.restored":            {En: "Restored {name}.", Zh: "已恢复备份 {name}。"},
	"ops.deleted_with_backup": {En: "Registration and database file removed. Final backup: {name}.", Zh: "已删除租户登记和数据库文件，最终备份：{name}。"},
	"ops.tenant_task_failed":  {En: "{kind} on {tenant} failed: {detail}", Zh: "租户 {tenant} 的 {kind} 任务失败：{detail}"},
	"ops.db_answered":         {En: "The database answered in {ms} ms.", Zh: "数据库连接正常，耗时 {ms} 毫秒。"},
	"ops.system_check_done":   {En: "System check finished.", Zh: "系统检查已完成。"},
	"selfcheck.probe_ran":     {En: "ran the probe {ms} ms after it was queued", Zh: "探测任务在入队 {ms} 毫秒后已被 worker 执行。"},
	"selfcheck.probe_timeout": {
		En: "no worker ran the probe within {wait}: start queue:work for the default queue, and make sure workers share CACHE_STORE with the app",
		Zh: "{wait} 内没有 worker 执行探测任务：请为默认队列启动 queue:work，并确保 worker 与应用共用 CACHE_STORE。",
	},
	"selfcheck.no_worker_driver": {En: "{driver} driver runs no separate worker", Zh: "{driver} 驱动没有独立的 worker 进程。"},
	"selfcheck.app_url_local":    {En: "{url} ({env}: https not required)", Zh: "{url}（{env} 环境无需 https）"},
	"selfcheck.app_url_https":    {En: "APP_URL is {host}: payment and login callbacks need https", Zh: "APP_URL 使用的是 {host}，支付和登录回调需要 https。"},
	"selfcheck.app_url_private": {
		En: "APP_URL host {host} can't be reached from outside, so callbacks will fail",
		Zh: "APP_URL 的主机 {host} 无法从外部访问，回调将失败。",
	},
	"selfcheck.no_payment":     {En: "no payment channel is enabled", Zh: "没有启用的支付渠道。"},
	"selfcheck.mail_mailer":    {En: "platform mail uses MAIL_MAILER", Zh: "平台邮件使用 MAIL_MAILER。"},
	"selfcheck.mail_fallback":  {En: "no platform mail server saved; MAIL_MAILER is used", Zh: "未保存平台邮件服务器，将使用 MAIL_MAILER。"},
	"selfcheck.mail_logged_in": {En: "{count} logged in: {hosts}", Zh: "已登录 {count} 台邮件服务器：{hosts}"},
}

var byEnglish map[string]string
var templates []template

// fieldLabelsZh maps English field words inside framework validation sentences.
// Wire into supported via localeDef.FieldLabels; add another map for a new language.
var fieldLabelsZh = map[string]string{
	"name": "名称", "email": "邮箱", "password": "密码", "slug": "标识",
	"title": "标题", "body": "正文", "description": "描述", "code": "代码",
	"phone": "手机号", "status": "状态", "note": "备注", "amount": "金额",
	"currency": "币种", "quantity": "数量", "host": "主机", "port": "端口",
	"captcha token": "验证码", "captcha_token": "验证码",
	"current password": "当前密码", "password confirmation": "确认密码",
	"site name": "站点名称", "support email": "支持邮箱", "default timezone": "默认时区",
	"database url": "数据库连接", "admin name": "管理员名称", "admin email": "管理员邮箱",
	"admin password": "管理员密码", "role ids": "角色", "permission ids": "权限",
	"domains": "域名", "backup": "备份", "provider": "服务商",
}

func init() {
	initLocales()
	byEnglish = make(map[string]string, len(messages))
	for key, e := range messages {
		if e.En != "" && !strings.Contains(e.En, "{") {
			byEnglish[e.En] = key
		}
	}
	templates = compileTemplates()
}
