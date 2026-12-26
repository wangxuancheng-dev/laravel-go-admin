import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { AuthShell } from '@/components/auth-shell';
import { PasswordField, TextField } from '@/components/form-fields';
import { PageTitle } from '@/components/page-title';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';

export default function ResetPassword({ token, email }: { token: string; email: string }) {
    const t = useT();
    const form = useForm({
        token,
        email,
        password: '',
        password_confirmation: '',
    });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post('/reset-password', {
            onFinish: () => form.reset('password', 'password_confirmation'),
        });
    }

    return (
        <>
            <PageTitle title={t('Reset password')} />
            <AuthShell showTimezone>
                <Card>
                    <CardHeader>
                        <CardTitle>{t('Reset password')}</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <form className="space-y-4" onSubmit={submit}>
                            <TextField
                                id="email"
                                label={t('Email')}
                                type="email"
                                autoComplete="username"
                                required
                                readOnly
                                value={form.data.email}
                                onChange={(e) => form.setData('email', e.target.value)}
                                error={form.errors.email}
                            />
                            <PasswordField
                                id="password"
                                label={t('Password')}
                                autoComplete="new-password"
                                required
                                autoFocus
                                value={form.data.password}
                                onChange={(e) => form.setData('password', e.target.value)}
                                hint={t('At least 8 characters with upper, lower, and a number.')}
                                error={form.errors.password}
                            />
                            <PasswordField
                                id="password_confirmation"
                                label={t('Confirm password')}
                                autoComplete="new-password"
                                required
                                value={form.data.password_confirmation}
                                onChange={(e) => form.setData('password_confirmation', e.target.value)}
                                error={form.errors.password_confirmation}
                            />
                            <Button className="w-full" disabled={form.processing}>
                                {form.processing ? t('Saving...') : t('Reset password')}
                            </Button>
                        </form>
                    </CardContent>
                </Card>
            </AuthShell>
        </>
    );
}
