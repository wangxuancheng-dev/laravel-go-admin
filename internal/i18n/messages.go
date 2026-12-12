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
	"ops.cache_cleared":       {En: "Cache store `{store}` cleared.", Zh: "缓存存储 `{store}` 已清空。"},
	"ops.restart_sent":        {En: "Restart signal sent.", Zh: "已发送重启信号。"},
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

	"profile.current_password":    {En: "Enter your current password to change your email or password.", Zh: "修改邮箱或密码请先输入当前密码。"},
	"profile.updated":             {En: "Profile updated.", Zh: "个人资料已更新。"},
	"profile.sessions_signed_out": {En: "Other sessions have been signed out.", Zh: "其他会话已退出。"},

	"registrations.invite_required": {En: "A valid invite is required.", Zh: "需要有效的邀请码。"},
	"users.workspace_limit":         {En: "This workspace has reached its plan's user limit.", Zh: "该工作区已达到套餐的用户数上限。"},

	"roles.created":       {En: "Role created.", Zh: "角色已创建。"},
	"roles.updated":       {En: "Role updated.", Zh: "角色已更新。"},
	"roles.trashed":       {En: "Role moved to trash.", Zh: "角色已移入回收站。"},
	"roles.restored":      {En: "Role restored.", Zh: "角色已恢复。"},
	"roles.force_deleted": {En: "Role permanently deleted.", Zh: "角色已永久删除。"},
	"roles.data_scope":    {En: "You can't give a role a data scope broader than your own.", Zh: "不能给角色设置比自己更大的数据范围。"},

	"departments.created":         {En: "Department created.", Zh: "部门已创建。"},
	"departments.updated":         {En: "Department updated.", Zh: "部门已更新。"},
	"departments.deleted":         {En: "Department deleted.", Zh: "部门已删除。"},
	"departments.cycle":           {En: "A department can't move under itself or one of its own.", Zh: "部门不能移到自身或其下级部门之下。"},
	"departments.delete_blocked":  {En: "Move its sub-departments and users elsewhere before deleting it.", Zh: "请先移走其子部门和用户，再删除该部门。"},
	"departments.parent_required": {En: "Choose a parent department.", Zh: "请选择上级部门。"},
	"departments.parent_scope":    {En: "You can only add departments inside your own.", Zh: "只能在自己的部门范围内添加部门。"},

	"domains.plan_limit":            {En: "Custom domain limit reached for your plan.", Zh: "已达到当前套餐的自定义域名数量上限。"},
	"domains.taken":                 {En: "That domain is already registered.", Zh: "该域名已被占用。"},
	"domains.added":                 {En: "Domain added. Configure DNS and verify ownership.", Zh: "域名已添加，请配置 DNS 后点击验证。"},
	"domains.verified":              {En: "Domain verified.", Zh: "域名验证通过。"},
	"domains.verify_failed":         {En: "DNS verification failed. Check your TXT or CNAME record and try again.", Zh: "DNS 验证失败，请检查 TXT 或 CNAME 记录后重试。"},
	"domains.verify_before_primary": {En: "Verify the domain before setting it as primary.", Zh: "请先完成域名验证，再设为主域名。"},
	"domains.primary_updated":       {En: "Primary domain updated.", Zh: "主域名已更新。"},
	"domains.removed":               {En: "Domain removed.", Zh: "域名已移除。"},

	"auth.social_no_account":        {En: "No account matches that sign-in, and registration is closed.", Zh: "没有匹配该登录的账户，且注册已关闭。"},
	"auth.social_verify_email":      {En: "Verify that email (or sign in with your password) before linking a social account.", Zh: "关联第三方账户前，请先验证该邮箱，或改用密码登录。"},
	"auth.social_email_linked":      {En: "That email is already linked to a different sign-in provider.", Zh: "该邮箱已关联到其他登录方式。"},
	"auth.social_email_unconfirmed": {En: "We couldn't confirm your email address.", Zh: "无法确认你的邮箱地址。"},

	"auth.current_password_incorrect": {En: "The current password is incorrect.", Zh: "当前密码不正确。"},
	"auth.code_required":              {En: "Enter your authentication code.", Zh: "请输入验证码。"},
	"auth.code_invalid":               {En: "The authentication code is invalid.", Zh: "验证码无效。"},
	"auth.too_many_attempts":          {En: "Too many attempts. Please try again later.", Zh: "尝试过多，请稍后再试。"},

	"passkeys.registered":      {En: "Passkey registered.", Zh: "通行密钥已注册。"},
	"passkeys.removed":         {En: "Passkey removed.", Zh: "通行密钥已移除。"},
	"passkeys.unavailable":     {En: "Passkey sign-in isn't available for this email.", Zh: "该邮箱无法使用通行密钥登录。"},
	"passkeys.session_expired": {En: "Passkey login session expired.", Zh: "通行密钥登录会话已过期。"},

	"login_security.saved": {En: "Login security policy saved.", Zh: "登录安全策略已保存。"},
	"login_security.lockout_add": {
		En: "This would lock you out: allow your own address ({ip}) first.",
		Zh: "这样会把你锁在外面：请先允许你自己的地址（{ip}）。",
	},
	"login_security.lockout_remove": {En: "Removing this entry would lock you out ({ip}).", Zh: "删除这条规则会把你锁在外面（{ip}）。"},

	"twofactor.already_enabled": {En: "Two-factor authentication is already enabled.", Zh: "两步验证已启用。"},
	"twofactor.enabled":         {En: "Two-factor authentication enabled.", Zh: "已启用两步验证。"},
	"twofactor.disabled":        {En: "Two-factor authentication disabled.", Zh: "已关闭两步验证。"},
	"twofactor.required":        {En: "Two-factor authentication is required for every account.", Zh: "所有账号都必须启用两步验证。"},

	"notifications.preferences_saved": {En: "Notification preferences saved.", Zh: "通知偏好已保存。"},

	"invites.created": {En: "Invite link created.", Zh: "邀请链接已创建。"},
	"invites.revoked": {En: "Invite revoked.", Zh: "邀请已撤销。"},

	"apitokens.verify_email": {En: "Verify your email address before issuing an API token.", Zh: "签发 API 令牌前请先验证邮箱。"},
	"apitokens.twofactor_required": {
		En: "Set up two-factor authentication in the console before issuing an API token.",
		Zh: "签发 API 令牌前，请先在控制台设置两步验证。",
	},
	"apitokens.created": {En: "Personal access token created. Copy it now; it is shown once.", Zh: "已创建个人访问令牌，请立即复制，仅显示一次。"},
	"apitokens.revoked": {En: "Token revoked.", Zh: "令牌已吊销。"},

	"apiclients.scopes":  {En: "A service key can only carry permissions you hold; an unrestricted one needs an administrator.", Zh: "服务密钥只能包含你拥有的权限；不受限密钥需要管理员。"},
	"apiclients.created": {En: "API client key created. Copy it now; it is shown once.", Zh: "已创建 API 客户端密钥，请立即复制，仅显示一次。"},
	"apiclients.revoked": {En: "API client revoked.", Zh: "API 客户端已吊销。"},
	"apiclients.rotated": {En: "API client key rotated. Copy it now; it is shown once.", Zh: "API 客户端密钥已轮换，请立即复制，仅显示一次。"},

	"users.already_disabled": {En: "User is already disabled.", Zh: "该用户已停用。"},
	"users.disabled":         {En: "User disabled. They can no longer sign in.", Zh: "用户已停用，无法再登录。"},
	"users.already_enabled":  {En: "User is already enabled.", Zh: "该用户已启用。"},
	"users.enabled":          {En: "User enabled.", Zh: "用户已启用。"},

	"exports.queued": {En: "Export queued. You will be notified when it is ready.", Zh: "导出已加入队列，就绪后会通知你。"},

	"imports.file_too_large": {En: "The file must not be greater than 10240 kilobytes.", Zh: "文件不能超过 10240 KB。"},
	"imports.queued":         {En: "Import queued. You will be notified when it finishes.", Zh: "导入已加入队列，完成后会通知你。"},

	"webhooks.created":      {En: "Webhook created. Copy the signing secret now.", Zh: "已创建 Webhook，请立即复制签名密钥。"},
	"webhooks.deleted":      {En: "Webhook deleted.", Zh: "Webhook 已删除。"},
	"webhooks.rotated":      {En: "Webhook signing secret rotated. Copy it now.", Zh: "Webhook 签名密钥已轮换，请立即复制。"},
	"webhooks.retry_queued": {En: "Webhook delivery queued for retry.", Zh: "Webhook 投递已重新入队。"},

	"entitlements.saved": {En: "Plan entitlements saved.", Zh: "套餐权益已保存。"},

	"addons.created": {En: "Add-on created.", Zh: "附加项已创建。"},
	"addons.saved":   {En: "Add-on saved.", Zh: "附加项已保存。"},
	"addons.in_use":  {En: "Tenants still have this add-on. Turn it off instead.", Zh: "仍有租户使用该附加项，请改为关闭。"},
	"addons.deleted": {En: "Add-on deleted.", Zh: "附加项已删除。"},

	"plans.created":     {En: "Plan created.", Zh: "套餐已创建。"},
	"plans.saved":       {En: "Plan saved.", Zh: "套餐已保存。"},
	"plans.in_use":      {En: "Move this plan's tenants to another plan first.", Zh: "请先把该套餐的租户换到其他套餐。"},
	"plans.free_locked": {En: "The free plan can't be removed.", Zh: "免费版不能删除。"},
	"plans.deleted":     {En: "Plan deleted.", Zh: "套餐已删除。"},

	"failedjobs.retry_queued": {En: "Failed job queued for retry.", Zh: "失败任务已重新入队。"},
	"failedjobs.discarded":    {En: "Failed job discarded.", Zh: "失败任务已丢弃。"},

	"scheduledtasks.already_running": {En: "The task is already running.", Zh: "该任务正在运行。"},
	"scheduledtasks.failed":          {En: "The task failed. Its result is in the list.", Zh: "任务执行失败，结果见列表。"},
	"scheduledtasks.finished":        {En: "Task finished.", Zh: "任务已执行完毕。"},

	"tasks.created":          {En: "Task created.", Zh: "任务已创建。"},
	"tasks.updated":          {En: "Task updated.", Zh: "任务已更新。"},
	"tasks.deleted":          {En: "Task deleted.", Zh: "任务已删除。"},
	"tasks.bulk_none_update": {En: "No matching tasks to update.", Zh: "没有可更新的任务。"},
	"tasks.bulk_updated":     {En: "Tasks updated.", Zh: "任务已更新。"},
	"tasks.bulk_none_delete": {En: "No matching tasks to delete.", Zh: "没有可删除的任务。"},
	"tasks.bulk_deleted":     {En: "Tasks deleted.", Zh: "任务已删除。"},

	"announcements.created":  {En: "Announcement created.", Zh: "公告已创建。"},
	"announcements.updated":  {En: "Announcement updated.", Zh: "公告已更新。"},
	"announcements.deleted":  {En: "Announcement deleted.", Zh: "公告已删除。"},
	"announcements.pinned":   {En: "Announcement pinned.", Zh: "公告已置顶。"},
	"announcements.unpinned": {En: "Announcement unpinned.", Zh: "公告已取消置顶。"},

	"dictionaries.trashed":             {En: "Dictionary moved to trash.", Zh: "字典已移入回收站。"},
	"dictionaries.restore_code_taken":  {En: "Can't restore: that code is already in use.", Zh: "无法恢复：该编码已被占用。"},
	"dictionaries.restored":            {En: "Dictionary restored.", Zh: "字典已恢复。"},
	"dictionaries.force_deleted":       {En: "Dictionary permanently deleted.", Zh: "字典已永久删除。"},
	"dictionaries.item_trashed":        {En: "Item moved to trash.", Zh: "条目已移入回收站。"},
	"dictionaries.restore_value_taken": {En: "Can't restore: that value is already in use.", Zh: "无法恢复：该值已被占用。"},
	"dictionaries.item_restored":       {En: "Item restored.", Zh: "条目已恢复。"},
	"dictionaries.item_force_deleted":  {En: "Item permanently deleted.", Zh: "条目已永久删除。"},

	"settings.saved":           {En: "Settings saved.", Zh: "设置已保存。"},
	"settings.watermark_saved": {En: "Watermark saved.", Zh: "水印设置已保存。"},

	"wallet.deposit_submitted":    {En: "Deposit request submitted.", Zh: "充值申请已提交。"},
	"wallet.deposit_cancelled":    {En: "Deposit request cancelled.", Zh: "充值申请已取消。"},
	"wallet.deposit_approved":     {En: "Deposit approved.", Zh: "充值已通过。"},
	"wallet.deposit_rejected":     {En: "Deposit rejected.", Zh: "充值已拒绝。"},
	"wallet.withdrawal_submitted": {En: "Withdrawal request submitted.", Zh: "提现申请已提交。"},
	"wallet.withdrawal_cancelled": {En: "Withdrawal request cancelled.", Zh: "提现申请已取消。"},
	"wallet.withdrawal_approved":  {En: "Withdrawal approved.", Zh: "提现已通过。"},
	"wallet.withdrawal_rejected":  {En: "Withdrawal rejected.", Zh: "提现已拒绝。"},
	"wallet.tenant_db_unavailable": {
		En: "Could not open the tenant database.",
		Zh: "无法打开租户数据库。",
	},
	"wallet.tenant_not_ready": {En: "Tenant wallet is only available while the tenant is ready.", Zh: "仅在租户就绪时可查看或调整钱包。"},
	"wallet.adjusted":         {En: "Wallet adjusted.", Zh: "钱包已调整。"},

	"payments.product_created":    {En: "Product created.", Zh: "产品已创建。"},
	"payments.product_updated":    {En: "Product updated.", Zh: "产品已更新。"},
	"payments.product_deleted":    {En: "Product deleted.", Zh: "产品已删除。"},
	"payments.credential_created": {En: "Credential created.", Zh: "凭据已创建。"},
	"payments.credential_updated": {En: "Credential updated.", Zh: "凭据已更新。"},
	"payments.credential_deleted": {En: "Credential deleted.", Zh: "凭据已删除。"},
	"payments.collect_updated":    {En: "Collect methods updated.", Zh: "收款方式已更新。"},
	"payments.grants_updated":     {En: "Tenant payment products updated.", Zh: "租户支付产品已更新。"},
	"payments.refund_amount":      {En: "Enter an amount up to what is left to refund.", Zh: "请输入不超过剩余可退金额的数值。"},
	"payments.refund_recorded":    {En: "Refund recorded.", Zh: "退款已记录。"},
	"payments.refund_failed":      {En: "Refund failed: {detail}", Zh: "退款失败：{detail}"},
	"payments.none_pending":       {En: "No pending payments to check.", Zh: "没有需要核对的待支付订单。"},
	"payments.reconcile_partial": {
		En: "Updated {updated} of {checked} pending payments; {failed} could not be checked.",
		Zh: "已更新 {checked} 笔待支付中的 {updated} 笔，{failed} 笔无法核对。",
	},
	"payments.reconcile_done": {En: "Updated {updated} of {checked} pending payments.", Zh: "已更新 {checked} 笔待支付中的 {updated} 笔。"},

	"billing.wallet_insufficient": {En: "Wallet balance can't cover this plan.", Zh: "余额不足以支付该套餐。"},
	"billing.wallet_renewed":      {En: "Plan renewed with wallet balance.", Zh: "已用余额续费套餐。"},

	"orders.cancel_pending_only": {En: "Only a pending order can be cancelled.", Zh: "只能取消待支付订单。"},
	"orders.cancelled":           {En: "Order cancelled.", Zh: "订单已取消。"},

	"sms.gateway_saved":  {En: "SMS gateway saved.", Zh: "短信网关已保存。"},
	"sms.alert_saved":    {En: "SMS alert number saved.", Zh: "短信提醒号码已保存。"},
	"sms.alert_required": {En: "Save an SMS alert number first.", Zh: "请先保存短信提醒号码。"},
	"sms.code_sent":      {En: "If that number is registered, we've texted it a code.", Zh: "如果该手机号已绑定账号，验证码已发送。"},
	"sms.code_texted":    {En: "We've texted a code to that number.", Zh: "验证码已发送到该手机号。"},
	"sms.phone_saved":    {En: "Phone number saved.", Zh: "手机号已保存。"},
	"sms.phone_removed":  {En: "Phone number removed.", Zh: "手机号已移除。"},
	"sms.code_invalid":   {En: "The code is invalid or has expired.", Zh: "验证码无效或已过期。"},
	"sms.phone_taken":    {En: "That number belongs to another account.", Zh: "该手机号已绑定其他账号。"},
	"sms.send_failed":    {En: "We couldn't send the text message. Try again in a few minutes.", Zh: "短信发送失败，请几分钟后重试。"},
	"sms.too_many":       {En: "Too many text messages requested. Please try again later.", Zh: "短信请求过于频繁，请稍后再试。"},

	"smtp.servers_saved":   {En: "Mail servers saved.", Zh: "邮件服务器设置已保存。"},
	"smtp.server_required": {En: "Save a mail server first.", Zh: "请先保存邮件服务器。"},
	"smtp.test_refused":    {En: "The mail server refused the test email: {detail}", Zh: "邮件服务器拒绝了测试邮件：{detail}"},
	"smtp.test_sent":       {En: "Test email sent to {email}.", Zh: "测试邮件已发送至 {email}。"},

	"telegram.chat_saved":    {En: "Telegram chat saved.", Zh: "Telegram 群组设置已保存。"},
	"telegram.chat_required": {En: "Save a Telegram chat first.", Zh: "请先保存 Telegram 群组。"},

	"oidc.login_saved":     {En: "OIDC login saved.", Zh: "OIDC 登录设置已保存。"},
	"feishu.login_saved":   {En: "Feishu login saved.", Zh: "飞书登录设置已保存。"},
	"dingtalk.login_saved": {En: "DingTalk login saved.", Zh: "钉钉登录设置已保存。"},
	"wecom.login_saved":    {En: "WeCom login saved.", Zh: "企业微信登录设置已保存。"},

	"users.restored":             {En: "User restored.", Zh: "用户已恢复。"},
	"users.email_updated_verify": {En: "Email updated. A new verification link has been sent.", Zh: "邮箱已更新，已发送新的验证链接。"},
	"users.sessions_revoked":     {En: "All sessions for this user will be signed out.", Zh: "该用户的所有会话将被退出。"},
	"users.password_reset_sent":  {En: "Password reset link sent.", Zh: "密码重置链接已发送。"},
	"users.force_deleted":        {En: "User permanently deleted.", Zh: "用户已永久删除。"},
	"users.own_admin_role":       {En: "You can't remove your own administrator role.", Zh: "不能移除你自己的管理员角色。"},
	"users.department_required":  {En: "Choose a department.", Zh: "请选择部门。"},
	"users.department_scope":     {En: "You can only put users in departments you can see.", Zh: "只能把用户放到你能看到的部门。"},

	"twofactor.cleared":   {En: "Two-factor authentication cleared.", Zh: "已清除两步验证。"},
	"twofactor.clear_own": {En: "Disable two-factor from your profile instead.", Zh: "请在个人资料中关闭自己的两步验证。"},

	"auth.session_expired":  {En: "Your sign-in has expired. Please sign in again.", Zh: "登录已过期，请重新登录。"},
	"auth.account_disabled": {En: "This account has been disabled.", Zh: "该账号已停用。"},

	"tenants.provisioned":      {En: "Tenant provisioned.", Zh: "租户已开通。"},
	"tenants.profile_updated":  {En: "Tenant profile updated.", Zh: "租户资料已更新。"},
	"tenants.plan_updated":     {En: "Tenant plan updated.", Zh: "租户套餐已更新。"},
	"tenants.operation_busy":   {En: "Another operation on this tenant hasn't finished yet.", Zh: "该租户还有未完成的操作。"},
	"tenants.suspend_first":    {En: "Suspend the tenant first.", Zh: "请先暂停该租户。"},
	"tenants.operation_queued": {En: "Operation queued.", Zh: "操作已加入队列。"},
	"tenants.database_changed": {En: "Tenant database changed.", Zh: "租户数据库已更换。"},
	"tenants.storage_saved":    {En: "Tenant storage saved. Run migrate storage to copy existing files.", Zh: "租户存储已保存。请运行 migrate storage 复制已有文件。"},
	"tenants.storage_cleared":  {En: "Tenant storage cleared; shared platform disks are used again.", Zh: "已清除租户存储，重新使用平台共享磁盘。"},
	"tenants.storage_unreachable": {
		En: "That storage can't be reached. The details are in the server log.",
		Zh: "无法连接该存储，详情见服务器日志。",
	},
	"tenants.storage_ok": {En: "Storage answered; read and write succeeded.", Zh: "存储响应正常，读写成功。"},
	"tenants.db_unusable_resume": {
		En: "The database can't be reached or holds no tenant schema. Fix it or probe again before resuming.",
		Zh: "数据库无法连接或没有租户结构。请修复或重新探测后再恢复。",
	},
	"tenants.resumed":   {En: "Tenant resumed.", Zh: "租户已恢复。"},
	"tenants.suspended": {En: "Tenant suspended.", Zh: "租户已暂停。"},
	"tenants.gone":      {En: "The tenant no longer exists.", Zh: "该租户已不存在。"},
	"tenants.db_unusable": {
		En: "The database can't be reached or holds no tenant schema. The details are in the server log.",
		Zh: "数据库无法连接或没有租户结构，详情见服务器日志。",
	},
	"tenants.db_unusable_target": {
		En: "That database can't be reached or holds no tenant schema. The details are in the server log.",
		Zh: "该数据库无法连接或没有租户结构，详情见服务器日志。",
	},
	"tenants.database_taken": {En: "That database is already used by another tenant or the platform.", Zh: "该数据库已被其他租户或平台使用。"},
	"tenants.domain_verify_failed": {
		En: "DNS verification failed. Check the domain's TXT or CNAME record.",
		Zh: "DNS 验证失败，请检查该域名的 TXT 或 CNAME 记录。",
	},
	"tenants.domain_taken":             {En: "That domain is already assigned to another tenant.", Zh: "该域名已分配给其他租户。"},
	"tenants.migrations_none_selected": {En: "No selected ready or suspended tenants to migrate.", Zh: "所选租户中没有可迁移的就绪或已暂停租户。"},
	"tenants.migrations_none":          {En: "No ready or suspended tenants to migrate.", Zh: "没有可迁移的就绪或已暂停租户。"},
	"tenants.migrations_all_busy":      {En: "Every selected tenant already has an operation running.", Zh: "所选租户都已有正在进行的操作。"},
	"tenants.migrations_queued":        {En: "Queued migrations for {count} tenants.", Zh: "已为 {count} 个租户加入迁移队列。"},
	"tenants.migrations_queued_busy": {
		En: "Queued migrations for {queued} tenants. {busy} skipped (busy).",
		Zh: "已为 {queued} 个租户加入迁移队列，{busy} 个因忙碌被跳过。",
	},

	"impersonation.not_ready":    {En: "Tenant must be ready for impersonation.", Zh: "租户须处于就绪状态才能模拟登录。"},
	"impersonation.link_created": {En: "Impersonation link created. Open it within 5 minutes.", Zh: "已创建模拟登录链接，请在 5 分钟内打开。"},
	"impersonation.token_issued": {En: "Impersonation token issued. Copy it now; it is shown once.", Zh: "已签发模拟登录令牌，请立即复制，仅显示一次。"},
	"impersonation.signed_in":    {En: "You are signed in via platform impersonation.", Zh: "你已通过平台模拟登录。"},

	"media.folder_taken":      {En: "A folder with this name already exists.", Zh: "已有同名文件夹。"},
	"media.replace_kind":      {En: "An image can only be replaced by an image, and other files by files that aren't images.", Zh: "图片只能用图片替换，其他文件只能用非图片文件替换。"},
	"media.type_not_allowed":  {En: "This file type is not allowed.", Zh: "不允许该文件类型。"},
	"media.too_large":         {En: "The file is too large.", Zh: "文件过大。"},
	"media.storage_full":      {En: "Your plan's storage is full. Delete files or upgrade the plan.", Zh: "套餐存储空间已满，请删除文件或升级套餐。"},
	"media.private_plan":      {En: "Private files need a plan with media protection.", Zh: "私有文件需要带媒体保护的套餐。"},
	"media.in_use_no_private": {En: "This file is in use, so it can't be made private.", Zh: "该文件正在使用，无法改为私有。"},
	"media.share_public":      {En: "Public files can be shared with their own link.", Zh: "公开文件可使用其自身链接分享。"},

	"articles.category_name_taken": {En: "A category with this name already exists.", Zh: "已有同名分类。"},
	"articles.category_slug_taken": {En: "A category with this slug already exists.", Zh: "已有使用该标识的分类。"},

	"integrations.app_secret_required":    {En: "Enter the app secret.", Zh: "请填写应用密钥。"},
	"integrations.client_secret_required": {En: "Enter the client secret.", Zh: "请填写客户端密钥。"},
	"integrations.agent_id_required":      {En: "Enter the agent ID.", Zh: "请填写应用 AgentId。"},
	"integrations.bot_token_required":     {En: "Enter the bot token.", Zh: "请填写机器人令牌。"},
	"integrations.field_required":         {En: "This field is required.", Zh: "该字段不能为空。"},
	"payments.day_format":                 {En: "Use a date like 2026-12-08.", Zh: "请使用 2026-12-08 这样的日期格式。"},
	"payments.unknown_provider":           {En: "Unknown payment provider.", Zh: "未知的支付渠道。"},
	"wallet.insufficient_balance":         {En: "Amount exceeds the available balance.", Zh: "金额超过可用余额。"},

	"logs.datetime_range": {En: "Use YYYY-MM-DD or YYYY-MM-DDTHH:MM datetimes, with From on or before To.", Zh: "请使用 YYYY-MM-DD 或 YYYY-MM-DDTHH:MM，且开始时间不能晚于结束时间。"},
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
