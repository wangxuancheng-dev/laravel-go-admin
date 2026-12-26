import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { AuthShell } from '@/components/auth-shell';
import { TextField } from '@/components/form-fields';
import { PageTitle } from '@/components/page-title';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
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
            <PageTitle title={t('Two-factor authentication')} />
            <AuthShell>
                <Card>
                    <CardHeader>
                        <CardTitle>{t('Two-factor authentication')}</CardTitle>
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
            </AuthShell>
        </>
    );
}
