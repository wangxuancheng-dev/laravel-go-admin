import { Head, Link, useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { useEffect, useRef, useState } from 'react';

import { AuthNotice } from '@/components/auth-notice';
import { AuthShell } from '@/components/auth-shell';
import { CaptchaWidget, type CaptchaWidgetHandle } from '@/components/captcha-widget';
import { PasswordField, TextField } from '@/components/form-fields';
import { ModuleSections, type Section } from '@/components/module-sections';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import type { AltchaChallenge } from '@/lib/altcha';
import { useT } from '@/lib/i18n';
import { loginWithPasskey, loginWithPasskeyConditional } from '@/lib/passkeys';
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
    sections?: Section[];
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

    useEffect(() => {
        let active = true;
        void (async () => {
            if (!(await window.PublicKeyCredential?.isConditionalMediationAvailable?.())) return;
            try {
                const redirect = await loginWithPasskeyConditional();
                if (active) window.location.href = redirect;
            } catch (error) {
                // Aborted when the explicit passkey button starts its own ceremony.
                if (error instanceof Error && error.name === 'AbortError') return;
                console.error(error);
            }
        })();
        return () => {
            active = false;
        };
    }, []);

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
            <AuthShell showTimezone>
                <Card>
                    <CardHeader className="space-y-3">
                        {props.logo_url ? (
                            <img src={props.logo_url} alt="" className="mx-auto h-12 w-12 rounded-lg object-contain" />
                        ) : null}
                        <CardTitle className={props.logo_url ? 'text-center' : undefined}>{props.name}</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <AuthNotice error={passkeyError} />
                        <form className="space-y-4" onSubmit={submit}>
                            <TextField
                                id="email"
                                label={t('Email')}
                                type="email"
                                autoComplete="username webauthn"
                                autoFocus
                                required
                                value={form.data.email}
                                onChange={(event) => form.setData('email', event.target.value)}
                                error={form.errors.email}
                            />
                            <PasswordField
                                id="password"
                                label={t('Password')}
                                autoComplete="current-password"
                                required
                                value={form.data.password}
                                onChange={(event) => form.setData('password', event.target.value)}
                                error={form.errors.password}
                            />
                            <div className="flex items-center justify-between gap-3">
                                <label className="flex items-center gap-2 text-sm text-zinc-600 dark:text-zinc-400">
                                    <input
                                        type="checkbox"
                                        checked={form.data.remember}
                                        onChange={(event) => form.setData('remember', event.target.checked)}
                                    />
                                    {t('Remember me')}
                                </label>
                                <Link
                                    href="/forgot-password"
                                    className="text-sm text-zinc-600 underline-offset-4 hover:underline dark:text-zinc-400"
                                >
                                    {t('Forgot password')}
                                </Link>
                            </div>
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
                            {props.demo && (
                                <p className="text-xs text-zinc-500 dark:text-zinc-400">
                                    {t('Demo')}: admin@example.com / Admin123
                                </p>
                            )}
                        </form>
                    </CardContent>
                </Card>
                <ModuleSections page="login" sections={props.sections ?? []} />
            </AuthShell>
        </>
    );
}
