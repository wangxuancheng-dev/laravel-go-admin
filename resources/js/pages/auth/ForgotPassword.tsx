import { Head, Link, useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { TextField } from '@/components/form-fields';
import { LocaleSwitcher } from '@/components/locale-switcher';
import { TimezoneSwitcher } from '@/components/timezone-switcher';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';
import type { SharedProps } from '@/types';

export default function ForgotPassword() {
    const { props } = usePage<SharedProps>();
    const t = useT();
    const form = useForm({ email: '' });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post('/forgot-password');
    }

    return (
        <>
            <Head title={t('Forgot password')} />
            <div className="flex min-h-screen flex-col items-center justify-center gap-4 bg-zinc-100 px-4">
                <Card className="w-full max-w-md">
                    <CardHeader>
                        <CardTitle>{t('Forgot password')}</CardTitle>
                        <CardDescription>{t('Enter your email and we will send a reset link.')}</CardDescription>
                    </CardHeader>
                    <CardContent>
                        {props.status ? (
                            <p role="status" className="mb-4 text-sm text-zinc-700">
                                {t(String(props.status))}
                            </p>
                        ) : null}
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
                                <Link href="/login" className="text-zinc-600 underline-offset-4 hover:underline">
                                    {t('Back to sign in')}
                                </Link>
                            </p>
                        </form>
                    </CardContent>
                </Card>
                <div className="flex items-center gap-1">
                    <TimezoneSwitcher />
                    <LocaleSwitcher />
                </div>
            </div>
        </>
    );
}
