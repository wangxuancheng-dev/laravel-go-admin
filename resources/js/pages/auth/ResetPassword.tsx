import { Head, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { TextField } from '@/components/form-fields';
import { LocaleSwitcher } from '@/components/locale-switcher';
import { ThemeSwitcher } from '@/components/theme-switcher';
import { TimezoneSwitcher } from '@/components/timezone-switcher';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';

export default function ResetPassword({ token, email }: { token: string; email: string }) {
    const t = useT();
    const form = useForm({
        token,
        email: email ?? '',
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
            <Head title={t('Reset password')} />
            <div className="flex min-h-screen flex-col items-center justify-center gap-4 bg-zinc-100 dark:bg-zinc-800 px-4">
                <Card className="w-full max-w-md">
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
                            <TextField
                                id="password"
                                label={t('Password')}
                                type="password"
                                autoComplete="new-password"
                                required
                                autoFocus
                                value={form.data.password}
                                onChange={(e) => form.setData('password', e.target.value)}
                                hint={t('At least 8 characters with upper, lower, and a number.')}
                                error={form.errors.password}
                            />
                            <TextField
                                id="password_confirmation"
                                label={t('Confirm password')}
                                type="password"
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
                <div className="flex items-center gap-1">
                    <TimezoneSwitcher />
                    <LocaleSwitcher />
                    <ThemeSwitcher />
                </div>
            </div>
        </>
    );
}
