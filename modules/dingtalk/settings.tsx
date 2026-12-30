import { router, useForm } from '@inertiajs/react';
import { useEffect, useState, type FormEvent } from 'react';

import { PasswordField, SwitchField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';

type AlertBot = { alert: string; webhook: string; has_secret: boolean };

type DingTalkBot = {
    webhook: string;
    has_secret: boolean;
    alerts: AlertBot[];
};

export default function DingTalkBotForm({ bot }: { bot: DingTalkBot }) {
    const t = useT();
    const base = useBase();
    const editable = useCan()('settings.manage');
    const [hasSecret, setHasSecret] = useState(bot.has_secret);
    const [alertSecrets, setAlertSecrets] = useState(() => bot.alerts.map((alert) => alert.has_secret));
    const form = useForm({
        webhook: bot.webhook,
        secret: '',
        clear_secret: false,
        alerts: bot.alerts.map(({ alert, webhook }) => ({ alert, webhook, secret: '' })),
    });
    useUnsavedChanges(form.isDirty && !form.processing);
    const errors = form.errors as Record<string, string | undefined>;
    const saved = bot.webhook !== '' || bot.alerts.some((alert) => alert.webhook !== '');

    useEffect(() => {
        setHasSecret(bot.has_secret);
        setAlertSecrets(bot.alerts.map((alert) => alert.has_secret));
    }, [bot.has_secret, bot.alerts]);

    function setAlert(index: number, field: 'webhook' | 'secret', value: string) {
        form.setData(
            'alerts',
            form.data.alerts.map((alert, i) => (i === index ? { ...alert, [field]: value } : alert)),
        );
    }
    const [testing, setTesting] = useState(false);

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put(`${base}/settings/dingtalk-bot`, {
            preserveScroll: true,
            onSuccess: () => {
                if (form.data.clear_secret) setHasSecret(false);
                else if (form.data.secret.trim() !== '') setHasSecret(true);
                setAlertSecrets((prev) =>
                    prev.map((had, index) => had || form.data.alerts[index]?.secret.trim() !== ''),
                );
                form.setData((data) => ({
                    ...data,
                    secret: '',
                    clear_secret: false,
                    alerts: data.alerts.map((alert) => ({ ...alert, secret: '' })),
                }));
                form.setDefaults();
            },
        });
    }

    function sendTest() {
        setTesting(true);
        router.post(
            `${base}/settings/dingtalk-bot/test`,
            {},
            { preserveScroll: true, onFinish: () => setTesting(false) },
        );
    }

    return (
        <form className="mt-6 space-y-6" autoComplete="off" onSubmit={submit}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('DingTalk group')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    <p className="text-sm text-zinc-500 dark:text-zinc-400">
                        {t('Team alerts, such as a plan ending, are also posted to this group by its custom bot.')}
                    </p>
                    <TextField
                        id="dingtalk_bot_webhook"
                        label={t('Webhook URL')}
                        placeholder="https://oapi.dingtalk.com/robot/send?access_token=..."
                        autoComplete="off"
                        disabled={!editable}
                        value={form.data.webhook}
                        onChange={(e) => form.setData('webhook', e.target.value)}
                        error={form.errors.webhook}
                    />
                    <PasswordField
                        id="dingtalk_bot_secret"
                        label={t('Signing secret')}
                        autoComplete="new-password"
                        saved={hasSecret}
                        hint={
                            hasSecret
                                ? t('Set. Leave empty to keep it.')
                                : t('Only if the bot has signature verification on.')
                        }
                        disabled={!editable || form.data.clear_secret}
                        value={form.data.secret}
                        onChange={(e) => form.setData('secret', e.target.value)}
                        error={form.errors.secret}
                    />
                    {hasSecret ? (
                        <SwitchField
                            id="dingtalk_bot_clear_secret"
                            label={t('Remove the signing secret')}
                            disabled={!editable}
                            checked={form.data.clear_secret}
                            onCheckedChange={(checked) => form.setData('clear_secret', checked)}
                        />
                    ) : null}
                    {form.data.alerts.length > 0 ? (
                        <div className="space-y-4 border-t border-zinc-200 pt-4 dark:border-zinc-800">
                            <div>
                                <p className="text-sm font-medium">{t('Per alert type')}</p>
                                <p className="text-sm text-zinc-500 dark:text-zinc-400">
                                    {t('Leave empty to use the group above.')}
                                </p>
                            </div>
                            {form.data.alerts.map((alert, index) => (
                                <div key={alert.alert} className="grid gap-3 sm:grid-cols-2">
                                    <TextField
                                        id={`dingtalk_bot_webhook_${alert.alert}`}
                                        label={t(alert.alert)}
                                        placeholder="https://oapi.dingtalk.com/robot/send?access_token=..."
                                        autoComplete="off"
                                        disabled={!editable}
                                        value={alert.webhook}
                                        onChange={(e) => setAlert(index, 'webhook', e.target.value)}
                                        error={errors[`alerts.${index}.webhook`]}
                                    />
                                    <PasswordField
                                        id={`dingtalk_bot_secret_${alert.alert}`}
                                        label={t('Signing secret')}
                                        autoComplete="new-password"
                                        saved={alertSecrets[index] ?? false}
                                        hint={alertSecrets[index] ? t('Set. Leave empty to keep it.') : undefined}
                                        disabled={!editable}
                                        value={alert.secret}
                                        onChange={(e) => setAlert(index, 'secret', e.target.value)}
                                        error={errors[`alerts.${index}.secret`]}
                                    />
                                </div>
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
