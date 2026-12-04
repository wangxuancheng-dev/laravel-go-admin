import { Head, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';

export default function TwoFactorChallenge() {
    const t = useT();
    const form = useForm({ code: '' });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post('/two-factor/challenge');
    }

    return (
        <>
            <Head title={t('Two-factor authentication')} />
            <div className="flex min-h-screen items-center justify-center bg-zinc-100 px-4">
                <Card className="w-full max-w-md">
                    <CardHeader>
                        <CardTitle>{t('Two-factor authentication')}</CardTitle>
                        <CardDescription>
                            {t('Enter an authenticator code or a recovery code to continue.')}
                        </CardDescription>
                    </CardHeader>
                    <CardContent>
                        <form className="space-y-4" onSubmit={submit}>
                            <TextField
                                id="code"
                                label={t('Authentication code')}
                                autoFocus
                                required
                                value={form.data.code}
                                onChange={(e) => form.setData('code', e.target.value)}
                                error={form.errors.code}
                            />
                            <Button className="w-full" disabled={form.processing}>
                                {form.processing ? t('Verifying...') : t('Verify')}
                            </Button>
                        </form>
                    </CardContent>
                </Card>
            </div>
        </>
    );
}
