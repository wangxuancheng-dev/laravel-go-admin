import { Head, Link, useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { useEffect, useState } from 'react';

import { AuthNotice } from '@/components/auth-notice';
import { TextField } from '@/components/form-fields';
import { LocaleSwitcher } from '@/components/locale-switcher';
import { TimezoneSwitcher } from '@/components/timezone-switcher';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';
import { loginWithPasskey } from '@/lib/passkeys';
import type { SharedProps } from '@/types';

type Form = {
    email: string;
    password: string;
    remember: boolean;
    website: string;
    captcha_token: string;
};

type LoginProps = SharedProps & {
    captcha_enabled?: boolean;
    captcha_driver?: string;
    captcha_site_key?: string;
    social_providers?: string[];
};

export default function Login() {
    const { props } = usePage<LoginProps>();
    const t = useT();
    const [passkeyBusy, setPasskeyBusy] = useState(false);
    const [passkeyError, setPasskeyError] = useState<string | null>(null);
    const form = useForm<Form>({
        email: '',
        password: '',
        remember: true,
        website: '',
        captcha_token: '',
    });

    useEffect(() => {
        if (!props.captcha_enabled || !props.captcha_site_key) return;
        const src =
            props.captcha_driver === 'hcaptcha'
                ? 'https://js.hcaptcha.com/1/api.js'
                : 'https://challenges.cloudflare.com/turnstile/v0/api.js';
        const script = document.createElement('script');
        script.src = src;
        script.async = true;
        document.body.appendChild(script);
        return () => {
            script.remove();
        };
    }, [props.captcha_enabled, props.captcha_driver, props.captcha_site_key]);

    function submit(event: FormEvent) {
        event.preventDefault();
        const tokenInput = document.querySelector<HTMLInputElement>(
            '[name="cf-turnstile-response"], [name="h-captcha-response"]',
        );
        if (tokenInput?.value) form.setData('captcha_token', tokenInput.value);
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
                        <AuthNotice error={passkeyError} />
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
                            {props.captcha_enabled && props.captcha_site_key ? (
                                <div
                                    className={props.captcha_driver === 'hcaptcha' ? 'h-captcha' : 'cf-turnstile'}
                                    data-sitekey={props.captcha_site_key}
                                />
                            ) : null}
                            {form.errors.captcha_token ? (
                                <p role="alert" className="text-sm text-red-600">
                                    {t(form.errors.captcha_token)}
                                </p>
                            ) : null}
                            <Button className="w-full" disabled={form.processing}>
                                {form.processing ? t('Signing in...') : t('Sign in')}
                            </Button>
                            {(props.social_providers ?? []).map((provider) => (
                                <Button key={provider} asChild variant="outline" className="w-full capitalize">
                                    <a href={`/auth/${provider}/redirect`}>
                                        {t('Continue with')} {provider}
                                    </a>
                                </Button>
                            ))}
                            <Button
                                type="button"
                                variant="outline"
                                className="w-full"
                                disabled={passkeyBusy || !form.data.email}
                                onClick={async () => {
                                    setPasskeyBusy(true);
                                    setPasskeyError(null);
                                    try {
                                        const redirect = await loginWithPasskey(form.data.email);
                                        window.location.href = redirect;
                                    } catch (error) {
                                        console.error(error);
                                        setPasskeyError('Passkey sign-in failed.');
                                    } finally {
                                        setPasskeyBusy(false);
                                    }
                                }}
                            >
                                {passkeyBusy ? t('Waiting...') : t('Sign in with passkey')}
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
