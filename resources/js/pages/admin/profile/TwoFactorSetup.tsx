import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { FieldError, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { QrCode } from '@/components/qr-code';
import { Alert } from '@/components/ui/alert';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import { useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';

export default function TwoFactorSetup({
    secret,
    uri,
    recovery,
    required,
}: {
    secret: string;
    uri: string;
    recovery: string[];
    required?: boolean;
}) {
    const t = useT();
    const base = useBase();
    const form = useForm({ code: '', recovery_ack: false });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post(`${base}/profile/two-factor`);
    }

    return (
        <Page title={t('Enable two-factor authentication')}>
            <div className="max-w-xl space-y-6">
                {required ? (
                    <Alert variant="warning">
                        {t('Every account must use two-factor authentication. Set it up to continue.')}
                    </Alert>
                ) : null}
                <Card>
                    <CardHeader>
                        <CardTitle>{t('Authenticator app')}</CardTitle>
                        <CardDescription>
                            {t(
                                'Scan the code with an authenticator app, such as Microsoft Authenticator, Google Authenticator or Tencent Authenticator, then enter the 6-digit code it shows.',
                            )}
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-4 text-sm">
                        <QrCode
                            value={uri}
                            label={t('Authenticator QR code')}
                            className="border border-zinc-200 dark:border-zinc-700"
                        />
                        <p className="text-zinc-600 dark:text-zinc-400">
                            {t("Can't scan? Enter this key in the app:")}{' '}
                            <code className="select-all break-all rounded bg-zinc-100 px-1 text-zinc-900 dark:bg-zinc-800 dark:text-zinc-100">
                                {secret}
                            </code>
                        </p>
                        <form className="space-y-3" onSubmit={submit}>
                            <TextField
                                id="code"
                                label={t('Authentication code')}
                                required
                                inputMode="numeric"
                                autoComplete="one-time-code"
                                value={form.data.code}
                                onChange={(e) => form.setData('code', e.target.value)}
                                error={form.errors.code}
                            />
                            <div className="space-y-2">
                                <label className="flex items-center gap-2 text-sm" htmlFor="recovery_ack">
                                    <Checkbox
                                        id="recovery_ack"
                                        checked={form.data.recovery_ack}
                                        onCheckedChange={(checked) => form.setData('recovery_ack', checked === true)}
                                    />
                                    {t('I saved my recovery codes.')}
                                </label>
                                <FieldError message={form.errors.recovery_ack} />
                            </div>
                            <Button disabled={form.processing || !form.data.recovery_ack}>{t('Confirm')}</Button>
                        </form>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader>
                        <CardTitle>{t('Recovery codes')}</CardTitle>
                        <CardDescription>{t('Store these somewhere safe. Each code works once.')}</CardDescription>
                    </CardHeader>
                    <CardContent>
                        <ul className="grid grid-cols-2 gap-2 font-mono text-sm">
                            {recovery.map((code) => (
                                <li key={code}>{code}</li>
                            ))}
                        </ul>
                    </CardContent>
                </Card>
            </div>
        </Page>
    );
}
