import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Alert } from '@/components/ui/alert';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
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
    const form = useForm({ code: '' });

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
                            {t('Add this secret in your authenticator app, then confirm with a code.')}
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-3 text-sm">
                        <p>
                            <span className="font-medium">{t('Secret')}: </span>
                            <code className="rounded bg-zinc-100 dark:bg-zinc-800 px-1">{secret}</code>
                        </p>
                        <p className="break-all text-zinc-600 dark:text-zinc-400">{uri}</p>
                        <form className="space-y-3" onSubmit={submit}>
                            <TextField
                                id="code"
                                label={t('Authentication code')}
                                required
                                value={form.data.code}
                                onChange={(e) => form.setData('code', e.target.value)}
                                error={form.errors.code}
                            />
                            <Button disabled={form.processing}>{t('Confirm')}</Button>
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
