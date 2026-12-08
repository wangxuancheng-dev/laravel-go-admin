/** Chinese for the dingtalk plugin's strings, merged into the locale by lib/i18n. */
export const zh: Record<string, string> = {
    'Send test message': '发送测试消息',
    'Per alert type': '按提醒类型',
    'DingTalk group': '钉钉群',
    'Leave empty to use the group above.': '留空则发到上面的群。',
    'Team alerts, such as a plan ending, are also posted to this group by its custom bot.':
        '套餐即将到期等团队提醒也会通过群里的自定义机器人发到这个群。',
    'Webhook URL': 'Webhook 地址',
    'Signing secret': '签名密钥',
    'Only if the bot has signature verification on.': '仅在机器人开启了签名校验时填写。',
    'Remove the signing secret': '移除签名密钥',
    'DingTalk group saved.': '钉钉群设置已保存。',
    'Save a DingTalk group webhook first.': '请先保存钉钉群的 Webhook 地址。',
    'Use the webhook URL of a DingTalk custom bot.': '请填写钉钉自定义机器人的 Webhook 地址。',
    DingTalk: '钉钉',
    'DingTalk login': '钉钉登录',
    'Client ID': 'Client ID',
    'Client secret': 'Client Secret',
    'Leave empty to turn DingTalk login off.': '留空则关闭钉钉登录。',
    'Trusted organizations': '信任的企业',
    "Corp IDs, comma-separated. Only these organizations' members can join by email; anyone else is shown their ID when they try.":
        '填写企业的 corpId，多个用逗号分隔。只有这些企业的成员能凭邮箱加入；其他企业的成员登录时会看到自己企业的 ID。',
    'Redirect URL': '重定向 URL',
    "Add it to the app's security settings.": '请添加到钉钉应用的「安全设置」中。',
    'Enter the app secret.': '请填写 Client Secret。',
    'DingTalk login saved.': '钉钉登录设置已保存。',
};

export const zhPatterns: [RegExp, string][] = [
    [
        /^Your DingTalk organization \((\S+)\) isn't trusted here\. Ask an administrator to add it\.$/,
        '你所在的钉钉企业（$1）未被信任，请联系管理员添加。',
    ],
];
