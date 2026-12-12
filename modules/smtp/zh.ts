/** Chinese for the smtp plugin's strings, merged into the locale by lib/i18n. */
export const zh: Record<string, string> = {
    'Custom mail server': '自定义邮件服务器',
    'Mail server': '邮件服务器',
    'Mail servers': '邮件服务器',
    'Add mail server': '添加邮件服务器',
    'Leave every host empty to send through the platform. Enabled servers are tried in turn; password reset and verification fall back to the platform if they all fail.':
        '主机全部留空则通过平台发信。已启用的服务器会轮流尝试；若全部失败，重置密码和邮箱验证邮件会改由平台发出。',
    'Leave every host empty to use the install mailer from the environment. Enabled servers are tried in turn.':
        '主机全部留空则使用环境变量中的安装发信配置。已启用的服务器会轮流尝试。',
    'Console': '控制台',
    'Leave the host empty to send through the platform. Password reset and verification emails fall back to the platform if this server fails.':
        '主机留空则通过平台发信。此服务器发送失败时，重置密码和邮箱验证邮件会改由平台发出。',
    'Last delivery failed:': '最近一次发送失败：',
    'SMTP host': 'SMTP 主机',
    'Encryption': '加密方式',
    'From address': '发件地址',
    'An address the server is allowed to send from, with SPF and DKIM set up for its domain.':
        '该服务器允许使用的发件地址，其域名需配置好 SPF 和 DKIM。',
    'From name': '发件人名称',
    'Send test email': '发送测试邮件',
    'None (local only)': '无加密（仅本地）',
    'Mail server saved.': '邮件服务器设置已保存。',
    'Mail servers saved.': '邮件服务器设置已保存。',
    'Save a mail server first.': '请先保存邮件服务器。',
    "Enter the server's host name only, such as smtp.example.com.": '只需填写服务器主机名，例如 smtp.example.com。',
};
