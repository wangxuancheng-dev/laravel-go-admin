import { router, useForm } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';

export default function SmsAlertForm({ alerts }: { alerts: { phone: string } }) {
    const t = useT();
    const editable = useCan()('settings.manage');
    const form = useForm({ phone: alerts.phone });
    const [testing, setTesting] = useState(false);

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put('/settings/sms', { preserveScroll: true, onSuccess: () => form.setDefaults() });
    }

    function sendTest() {
        setTesting(true);
        router.post('/settings/sms/test', {}, { preserveScroll: true, onFinish: () => setTesting(false) });
    }

    return (
        <form className="mt-6 space-y-6" autoComplete="off" onSubmit={submit}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('SMS alerts')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    <TextField
                        id="sms_alert_phone"
                        label={t('Alert phone number')}
                        type="tel"
                        placeholder="+86 138 0013 8000"
                        hint={t('Empty turns SMS alerts off.')}
                        disabled={!editable}
                        value={form.data.phone}
                        onChange={(event) => form.setData('phone', event.target.value)}
                        error={form.errors.phone}
                    />
                </CardContent>
            </Card>
            {editable ? (
                <div className="flex gap-2">
                    <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                    {alerts.phone !== '' ? (
                        <Button type="button" variant="outline" disabled={testing || form.isDirty} onClick={sendTest}>
                            {testing ? t('Sending...') : t('Send test message')}
                        </Button>
                    ) : null}
                </div>
            ) : null}
        </form>
    );
}
