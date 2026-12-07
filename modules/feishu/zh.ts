/** Chinese for the feishu plugin's strings, merged into the locale by lib/i18n. */
export const zh: Record<string, string> = {
    'Send test message': '发送测试消息',
    'Per alert type': '按提醒类型',
    'Feishu group': '飞书群',
    'Leave empty to use the group above.': '留空则发到上面的群。',
    'Team alerts, such as a plan ending, are also posted to this group by its custom bot.':
        '套餐即将到期等团队提醒也会通过群里的自定义机器人发到这个群。',
    'Webhook URL': 'Webhook 地址',
    'Signing secret': '签名密钥',
    'Only if the bot has signature verification on.': '仅在机器人开启了签名校验时填写。',
    'Remove the signing secret': '移除签名密钥',
    'Feishu group saved.': '飞书群设置已保存。',
    'Save a Feishu group webhook first.': '请先保存飞书群的 Webhook 地址。',
    'Use the webhook URL of a Feishu or Lark custom bot.': '请填写飞书或 Lark 自定义机器人的 Webhook 地址。',
    'Feishu login': '飞书登录',
    Feishu: '飞书',
    'App ID': 'App ID',
    'App secret': 'App Secret',
    'Leave empty to turn Feishu login off.': '留空则关闭飞书登录。',
    'Trusted organizations': '信任的企业',
    "Tenant keys, comma-separated. Only these organizations' members can join by email; anyone else is shown their key when they try.":
        '填写企业的 tenant_key，多个用逗号分隔。只有这些企业的成员能凭邮箱加入；其他企业的成员登录时会看到自己企业的 key。',
    'Redirect URL': '重定向 URL',
    "Add it to the app's security settings.": '请添加到飞书应用的「安全设置」中。',
    'Enter the app secret.': '请填写 App Secret。',
    'Feishu login saved.': '飞书登录设置已保存。',
};

export const zhPatterns: [RegExp, string][] = [
    [
        /^Your Feishu organization \((\S+)\) isn't trusted here\. Ask an administrator to add it\.$/,
        '你所在的飞书企业（$1）未被信任，请联系管理员添加。',
    ],
];
