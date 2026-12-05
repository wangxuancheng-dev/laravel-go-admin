import { Head, Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { AuthNotice } from '@/components/auth-notice';
import { TextField } from '@/components/form-fields';
import { LocaleSwitcher } from '@/components/locale-switcher';
import { ThemeSwitcher } from '@/components/theme-switcher';
import { TimezoneSwitcher } from '@/components/timezone-switcher';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';

export default function ForgotPassword() {
    const t = useT();
    const form = useForm({ email: '' });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post('/forgot-password');
    }

    return (
        <>
            <Head title={t('Forgot password')} />
            <div className="flex min-h-screen flex-col items-center justify-center gap-4 bg-zinc-100 dark:bg-zinc-800 px-4">
                <Card className="w-full max-w-md">
                    <CardHeader>
                        <CardTitle>{t('Forgot password')}</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <AuthNotice />
                        <form className="space-y-4" onSubmit={submit}>
                            <TextField
                                id="email"
                                label={t('Email')}
                                type="email"
                                autoComplete="username"
                                autoFocus
                                required
                                value={form.data.email}
                                onChange={(e) => form.setData('email', e.target.value)}
                                error={form.errors.email}
                            />
                            <Button className="w-full" disabled={form.processing}>
                                {form.processing ? t('Sending...') : t('Email password reset link')}
                            </Button>
                            <p className="text-center text-sm">
                                <Link
                                    href="/login"
                                    className="text-zinc-600 dark:text-zinc-400 underline-offset-4 hover:underline"
                                >
                                    {t('Back to sign in')}
                                </Link>
                            </p>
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
