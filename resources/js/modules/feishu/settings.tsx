import { router, useForm } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { SwitchField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';

type FeishuBot = {
    webhook: string;
    has_secret: boolean;
};

export default function FeishuBotForm({ bot }: { bot: FeishuBot }) {
    const t = useT();
    const editable = useCan()('settings.manage');
    const form = useForm({ webhook: bot.webhook, secret: '', clear_secret: false });
    const [testing, setTesting] = useState(false);

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put('/settings/feishu-bot', {
            preserveScroll: true,
            onSuccess: () => {
                form.setData('secret', '');
                form.setData('clear_secret', false);
                form.setDefaults();
            },
        });
    }

    function sendTest() {
        setTesting(true);
        router.post('/settings/feishu-bot/test', {}, { preserveScroll: true, onFinish: () => setTesting(false) });
    }

    return (
        <form className="mt-6 space-y-6" autoComplete="off" onSubmit={submit}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('Feishu group')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    <p className="text-sm text-zinc-500 dark:text-zinc-400">
                        {t('Team alerts, such as a plan ending, are also posted to this group by its custom bot.')}
                    </p>
                    <TextField
                        id="feishu_bot_webhook"
                        label={t('Webhook URL')}
                        placeholder="https://open.feishu.cn/open-apis/bot/v2/hook/..."
                        autoComplete="off"
                        disabled={!editable}
                        value={form.data.webhook}
                        onChange={(e) => form.setData('webhook', e.target.value)}
                        error={form.errors.webhook}
                    />
                    <TextField
                        id="feishu_bot_secret"
                        label={t('Signing secret')}
                        type="password"
                        autoComplete="new-password"
                        hint={
                            bot.has_secret
                                ? t('Set. Leave empty to keep it.')
                                : t('Only if the bot has signature verification on.')
                        }
                        disabled={!editable || form.data.clear_secret}
                        value={form.data.secret}
                        onChange={(e) => form.setData('secret', e.target.value)}
                        error={form.errors.secret}
                    />
                    {bot.has_secret ? (
                        <SwitchField
                            id="feishu_bot_clear_secret"
                            label={t('Remove the signing secret')}
                            disabled={!editable}
                            checked={form.data.clear_secret}
                            onCheckedChange={(checked) => form.setData('clear_secret', checked)}
                        />
                    ) : null}
                </CardContent>
            </Card>
            {editable ? (
                <div className="flex gap-2">
                    <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                    {bot.webhook ? (
                        <Button type="button" variant="outline" disabled={testing || form.isDirty} onClick={sendTest}>
                            {testing ? t('Sending...') : t('Send test message')}
                        </Button>
                    ) : null}
                </div>
            ) : null}
        </form>
    );
}
