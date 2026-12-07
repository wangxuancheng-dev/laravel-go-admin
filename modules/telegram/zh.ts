/** Chinese for the telegram plugin's strings, merged into the locale by lib/i18n. */
export const zh: Record<string, string> = {
    'Send test message': '发送测试消息',
    'Per alert type': '按提醒类型',
    'Telegram chat': 'Telegram 群组',
    'Team alerts, such as a plan ending, are also posted to this chat by its bot.':
        '套餐即将到期等团队提醒也会由机器人发到这个群组或频道。',
    'Chat ID': 'Chat ID',
    'Add the bot to each group or channel first.': '请先把机器人加入每个群组或频道。',
    'Leave empty to use the chat above.': '留空则发到上面的群组。',
    'Bot token': '机器人 Token',
    'From @BotFather.': '在 @BotFather 创建机器人时获得。',
    'Telegram chat saved.': 'Telegram 群组设置已保存。',
    'Save a Telegram chat first.': '请先保存 Telegram 群组。',
    'Enter the bot token.': '请填写机器人 Token。',
    "Use a numeric chat ID such as -1001234567890, or a public channel's @username.":
        '请填写数字 Chat ID（例如 -1001234567890），或公开频道的 @用户名。',
    'Use the token @BotFather gave the bot, such as 123456789:AA....':
        '请填写 @BotFather 给出的机器人 Token，例如 123456789:AA…。',
};

export const zhPatterns: [RegExp, string][] = [
    [/^Telegram refused the message to (\S+): (.+)$/, 'Telegram 拒绝了发往 $1 的消息：$2'],
];
