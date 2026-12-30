import { router, useForm } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';

type AlertBot = { alert: string; webhook: string };

type WeComBot = {
    webhook: string;
    alerts: AlertBot[];
};

const placeholder = 'https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=...';

export default function WeComBotForm({ bot }: { bot: WeComBot }) {
    const t = useT();
    const base = useBase();
    const editable = useCan()('settings.manage');
    const form = useForm({
        webhook: bot.webhook,
        alerts: bot.alerts.map(({ alert, webhook }) => ({ alert, webhook })),
    });
    useUnsavedChanges(form.isDirty && !form.processing);
    const errors = form.errors as Record<string, string | undefined>;
    const saved = bot.webhook !== '' || bot.alerts.some((alert) => alert.webhook !== '');
    const [testing, setTesting] = useState(false);

    function setAlert(index: number, webhook: string) {
        form.setData(
            'alerts',
            form.data.alerts.map((alert, i) => (i === index ? { ...alert, webhook } : alert)),
        );
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put(`${base}/settings/wecom-bot`, { preserveScroll: true, onSuccess: () => form.setDefaults() });
    }

    function sendTest() {
        setTesting(true);
        router.post(`${base}/settings/wecom-bot/test`, {}, { preserveScroll: true, onFinish: () => setTesting(false) });
    }

    return (
        <form className="mt-6 space-y-6" autoComplete="off" onSubmit={submit}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('WeCom group')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    <p className="text-sm text-zinc-500 dark:text-zinc-400">
                        {t('Team alerts, such as a plan ending, are also posted to this group by its bot.')}
                    </p>
                    <TextField
                        id="wecom_bot_webhook"
                        label={t('Webhook URL')}
                        placeholder={placeholder}
                        autoComplete="off"
                        disabled={!editable}
                        value={form.data.webhook}
                        onChange={(e) => form.setData('webhook', e.target.value)}
                        error={form.errors.webhook}
                    />
                    {form.data.alerts.length > 0 ? (
                        <div className="space-y-4 border-t border-zinc-200 pt-4 dark:border-zinc-800">
                            <div>
                                <p className="text-sm font-medium">{t('Per alert type')}</p>
                                <p className="text-sm text-zinc-500 dark:text-zinc-400">
                                    {t('Leave empty to use the group above.')}
                                </p>
                            </div>
                            {form.data.alerts.map((alert, index) => (
                                <TextField
                                    key={alert.alert}
                                    id={`wecom_bot_webhook_${alert.alert}`}
                                    label={t(alert.alert)}
                                    placeholder={placeholder}
                                    autoComplete="off"
                                    disabled={!editable}
                                    value={alert.webhook}
                                    onChange={(e) => setAlert(index, e.target.value)}
                                    error={errors[`alerts.${index}.webhook`]}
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
