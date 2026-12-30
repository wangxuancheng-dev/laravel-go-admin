import { router, useForm } from '@inertiajs/react';
import { useEffect, useState, type FormEvent } from 'react';

import { PasswordField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';

type AlertChat = { alert: string; chat_id: string };

type TelegramChat = {
    chat_id: string;
    has_token: boolean;
    alerts: AlertChat[];
};

export default function TelegramChatForm({ chat }: { chat: TelegramChat }) {
    const t = useT();
    const base = useBase();
    const editable = useCan()('settings.manage');
    const [hasToken, setHasToken] = useState(chat.has_token);
    const form = useForm({ chat_id: chat.chat_id, token: '', alerts: chat.alerts });
    useUnsavedChanges(form.isDirty && !form.processing);
    const errors = form.errors as Record<string, string | undefined>;
    const saved = hasToken && (form.data.chat_id !== '' || form.data.alerts.some((alert) => alert.chat_id !== ''));

    useEffect(() => {
        setHasToken(chat.has_token);
    }, [chat.has_token]);

    function setAlertChat(index: number, chatId: string) {
        form.setData(
            'alerts',
            form.data.alerts.map((alert, i) => (i === index ? { ...alert, chat_id: chatId } : alert)),
        );
    }
    const [testing, setTesting] = useState(false);

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put(`${base}/settings/telegram`, {
            preserveScroll: true,
            onSuccess: () => {
                if (form.data.token.trim() !== '') setHasToken(true);
                form.setData('token', '');
                form.setDefaults();
            },
        });
    }

    function sendTest() {
        setTesting(true);
        router.post(`${base}/settings/telegram/test`, {}, { preserveScroll: true, onFinish: () => setTesting(false) });
    }

    return (
        <form className="mt-6 space-y-6" autoComplete="off" onSubmit={submit}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('Telegram chat')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    <p className="text-sm text-zinc-500 dark:text-zinc-400">
                        {t('Team alerts, such as a plan ending, are also posted to this chat by its bot.')}
                    </p>
                    <TextField
                        id="telegram_chat_id"
                        label={t('Chat ID')}
                        placeholder="-1001234567890"
                        hint={t('Add the bot to each group or channel first.')}
                        autoComplete="off"
                        disabled={!editable}
                        value={form.data.chat_id}
                        onChange={(e) => form.setData('chat_id', e.target.value)}
                        error={form.errors.chat_id}
                    />
                    <PasswordField
                        id="telegram_bot_token"
                        label={t('Bot token')}
                        autoComplete="new-password"
                        placeholder="123456789:AA..."
                        saved={hasToken}
                        hint={hasToken ? t('Set. Leave empty to keep it.') : t('From @BotFather.')}
                        disabled={!editable}
                        value={form.data.token}
                        onChange={(e) => form.setData('token', e.target.value)}
                        error={form.errors.token}
                    />
                    {form.data.alerts.length > 0 ? (
                        <div className="space-y-4 border-t border-zinc-200 pt-4 dark:border-zinc-800">
                            <div>
                                <p className="text-sm font-medium">{t('Per alert type')}</p>
                                <p className="text-sm text-zinc-500 dark:text-zinc-400">
                                    {t('Leave empty to use the chat above.')}
                                </p>
                            </div>
                            {form.data.alerts.map((alert, index) => (
                                <TextField
                                    key={alert.alert}
                                    id={`telegram_chat_${alert.alert}`}
                                    label={t(alert.alert)}
                                    placeholder="-1001234567890"
                                    autoComplete="off"
                                    disabled={!editable}
                                    value={alert.chat_id}
                                    onChange={(e) => setAlertChat(index, e.target.value)}
                                    error={errors[`alerts.${index}.chat_id`]}
                                />
                            ))}
                        </div>
                    ) : null}
                </CardContent>
            </Card>
            {editable ? (
                <div className="flex gap-2">
                    <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                    {saved ? (
                        <Button type="button" variant="outline" disabled={testing || form.isDirty} onClick={sendTest}>
                            {testing ? t('Sending...') : t('Send test message')}
                        </Button>
                    ) : null}
                </div>
            ) : null}
        </form>
    );
}
