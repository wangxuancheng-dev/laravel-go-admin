import { Head, Link, useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { useRef, useState } from 'react';

import { AuthNotice } from '@/components/auth-notice';
import { CaptchaWidget, type CaptchaWidgetHandle } from '@/components/captcha-widget';
import { TextField } from '@/components/form-fields';
import { LocaleSwitcher } from '@/components/locale-switcher';
import { ThemeSwitcher } from '@/components/theme-switcher';
import { TimezoneSwitcher } from '@/components/timezone-switcher';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import type { AltchaChallenge } from '@/lib/altcha';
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
    captcha_challenge?: AltchaChallenge;
    social_providers?: string[];
};

export default function Login() {
    const { props } = usePage<LoginProps>();
    const t = useT();
    const captchaRef = useRef<CaptchaWidgetHandle>(null);
    const solvingRef = useRef(false);
    const [passkeyBusy, setPasskeyBusy] = useState(false);
    const [passkeyError, setPasskeyError] = useState<string | null>(null);
    const form = useForm<Form>({
        email: '',
        password: '',
        remember: true,
        website: '',
        captcha_token: '',
    });

    async function submit(event: FormEvent) {
        event.preventDefault();
        if (solvingRef.current || form.processing) return;
        solvingRef.current = true;
        const captchaToken = (await captchaRef.current?.token()) ?? '';
        solvingRef.current = false;
        form.transform((data) => ({ ...data, captcha_token: captchaToken }));
        form.post('/login', {
            onFinish: () => {
                form.reset('password');
                captchaRef.current?.reset();
            },
        });
    }

    return (
        <>
            <Head title={t('Sign in')} />
            <div className="flex min-h-screen flex-col items-center justify-center gap-4 bg-zinc-100 dark:bg-zinc-800 px-4">
                <Card className="w-full max-w-md">
                    <CardHeader>
                        <CardTitle>{props.name}</CardTitle>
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
                            <label className="flex items-center gap-2 text-sm text-zinc-600 dark:text-zinc-400">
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
                            {props.captcha_enabled ? (
                                <CaptchaWidget
                                    ref={captchaRef}
                                    driver={props.captcha_driver}
                                    siteKey={props.captcha_site_key}
                                    challenge={props.captcha_challenge}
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
                                    className="text-zinc-600 dark:text-zinc-400 underline-offset-4 hover:underline"
                                >
                                    {t('Forgot password')}
                                </Link>
                            </p>
                            {props.demo && (
                                <p className="text-xs text-zinc-500 dark:text-zinc-400">
                                    {t('Demo')}: admin@example.com / Admin123
                                </p>
                            )}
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
