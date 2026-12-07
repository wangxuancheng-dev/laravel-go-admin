/** Chinese for the smtp plugin's strings, merged into the locale by lib/i18n. */
export const zh: Record<string, string> = {
    'Mail server': '邮件服务器',
    'Leave the host empty to send through the platform. Password reset and verification emails fall back to the platform if this server fails.':
        '主机留空则通过平台发信。此服务器发送失败时，重置密码和邮箱验证邮件会改由平台发出。',
    'Last delivery failed:': '最近一次发送失败：',
    'SMTP host': 'SMTP 主机',
    Encryption: '加密方式',
    'From address': '发件地址',
    'An address the server is allowed to send from, with SPF and DKIM set up for its domain.':
        '该服务器允许使用的发件地址，其域名需配置好 SPF 和 DKIM。',
    'From name': '发件人名称',
    'Send test email': '发送测试邮件',
    'Mail server saved.': '邮件服务器设置已保存。',
    'Save a mail server first.': '请先保存邮件服务器。',
    "Enter the server's host name only, such as smtp.example.com.": '只需填写服务器主机名，例如 smtp.example.com。',
};
