import { Head, Link, useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { TextField } from '@/components/form-fields';
import { LocaleSwitcher } from '@/components/locale-switcher';
import { TimezoneSwitcher } from '@/components/timezone-switcher';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';
import type { SharedProps } from '@/types';

type Form = {
    email: string;
    password: string;
    remember: boolean;
    website: string;
};

export default function Login() {
    const { props } = usePage<SharedProps>();
    const t = useT();
    const form = useForm<Form>({
        email: '',
        password: '',
        remember: true,
        website: '',
    });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post('/login', { onFinish: () => form.reset('password') });
    }

    return (
        <>
            <Head title={t('Sign in')} />
            <div className="flex min-h-screen flex-col items-center justify-center gap-4 bg-zinc-100 px-4">
                <Card className="w-full max-w-md">
                    <CardHeader>
                        <CardTitle>{props.name}</CardTitle>
                        <CardDescription>
                            {props.console === 'platform'
                                ? t('Sign in to the platform console.')
                                : t('Sign in to the admin console.')}
                        </CardDescription>
                    </CardHeader>
                    <CardContent>
                        <form className="space-y-4" onSubmit={submit}>
                            <TextField
                                id="email"
                                label={t('Email')}
                                type="email"
                                autoComplete="username"
                                autoFocus
                                required
                                value={form.data.email}
                                onChange={(event) => form.setData('email', event.target.value)}
                                error={form.errors.email}
                            />
                            <TextField
                                id="password"
                                label={t('Password')}
                                type="password"
                                autoComplete="current-password"
                                required
                                value={form.data.password}
                                onChange={(event) => form.setData('password', event.target.value)}
                                error={form.errors.password}
                            />
                            <label className="flex items-center gap-2 text-sm text-zinc-600">
                                <input
                                    type="checkbox"
                                    checked={form.data.remember}
                                    onChange={(event) => form.setData('remember', event.target.checked)}
                                />
                                {t('Remember me')}
                            </label>
                            <input
                                tabIndex={-1}
                                autoComplete="off"
                                className="hidden"
                                value={form.data.website}
                                onChange={(event) => form.setData('website', event.target.value)}
                                aria-hidden
                            />
                            <Button className="w-full" disabled={form.processing}>
                                {form.processing ? t('Signing in...') : t('Sign in')}
                            </Button>
                            <p className="text-center text-sm">
                                <Link
                                    href="/forgot-password"
                                    className="text-zinc-600 underline-offset-4 hover:underline"
                                >
                                    {t('Forgot password')}
                                </Link>
                            </p>
                            {props.demo && (
                                <p className="text-xs text-zinc-500">{t('Demo')}: admin@example.com / Admin123</p>
                            )}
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
