import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { AuthNotice } from '@/components/auth-notice';
import { AuthShell } from '@/components/auth-shell';
import { TextField } from '@/components/form-fields';
import { PageTitle } from '@/components/page-title';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';

export default function VerifyEmail({ email }: { email: string }) {
    const t = useT();
    const resendForm = useForm({});
    const emailForm = useForm({ email, current_password: '' });

    function resend(event: FormEvent) {
        event.preventDefault();
        resendForm.post('/email/verification-notification');
    }

    function updateEmail(event: FormEvent) {
        event.preventDefault();
        emailForm.put('/email/verification-address', {
            onFinish: () => emailForm.reset('current_password'),
        });
    }

    return (
        <>
            <PageTitle title={t('Verify email')} />
            <AuthShell>
                <Card>
                    <CardHeader>
                        <CardTitle>{t('Verify email')}</CardTitle>
                        <CardDescription>
                            {t('Please check your inbox for a verification link before continuing.')}
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        <AuthNotice />
                        <form onSubmit={resend}>
                            <Button className="w-full" disabled={resendForm.processing}>
                                {resendForm.processing ? t('Sending...') : t('Resend verification email')}
                            </Button>
                        </form>
                        <form
                            className="space-y-3 border-t border-zinc-200 pt-4 dark:border-zinc-800"
                            onSubmit={updateEmail}
                        >
                            <TextField
                                id="email"
                                label={t('Email')}
                                type="email"
                                required
                                value={emailForm.data.email}
                                onChange={(event) => emailForm.setData('email', event.target.value)}
                                error={emailForm.errors.email}
                            />
                            <TextField
                                id="current_password"
                                label={t('Current password')}
                                type="password"
                                required
                                autoComplete="current-password"
                                value={emailForm.data.current_password}
                                onChange={(event) => emailForm.setData('current_password', event.target.value)}
                                error={emailForm.errors.current_password}
                            />
                            <Button className="w-full" variant="outline" disabled={emailForm.processing}>
                                {emailForm.processing ? t('Saving...') : t('Change email and resend')}
                            </Button>
                        </form>
                    </CardContent>
                </Card>
            </AuthShell>
        </>
    );
}
