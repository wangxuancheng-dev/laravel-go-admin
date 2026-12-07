import { router, useForm } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';

type TelegramChat = {
    chat_id: string;
    has_token: boolean;
};

export default function TelegramChatForm({ chat }: { chat: TelegramChat }) {
    const t = useT();
    const editable = useCan()('settings.manage');
    const form = useForm({ chat_id: chat.chat_id, token: '' });
    const [testing, setTesting] = useState(false);

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put('/settings/telegram', {
            preserveScroll: true,
            onSuccess: () => {
                form.setData('token', '');
                form.setDefaults();
            },
        });
    }

    function sendTest() {
        setTesting(true);
        router.post('/settings/telegram/test', {}, { preserveScroll: true, onFinish: () => setTesting(false) });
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
                        hint={t('Add the bot to the group or channel first. Leave empty to turn this off.')}
                        autoComplete="off"
                        disabled={!editable}
                        value={form.data.chat_id}
                        onChange={(e) => form.setData('chat_id', e.target.value)}
                        error={form.errors.chat_id}
                    />
                    <TextField
                        id="telegram_bot_token"
                        label={t('Bot token')}
                        type="password"
                        autoComplete="new-password"
                        placeholder="123456789:AA..."
                        hint={chat.has_token ? t('Set. Leave empty to keep it.') : t('From @BotFather.')}
                        disabled={!editable}
                        value={form.data.token}
                        onChange={(e) => form.setData('token', e.target.value)}
                        error={form.errors.token}
                    />
                </CardContent>
            </Card>
            {editable ? (
                <div className="flex gap-2">
                    <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                    {chat.chat_id && chat.has_token ? (
                        <Button type="button" variant="outline" disabled={testing || form.isDirty} onClick={sendTest}>
                            {testing ? t('Sending...') : t('Send test message')}
                        </Button>
                    ) : null}
                </div>
            ) : null}
        </form>
    );
}
