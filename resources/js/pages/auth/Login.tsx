import { Head, Link, useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { useEffect, useRef, useState } from 'react';

import { AuthNotice } from '@/components/auth-notice';
import { AuthShell } from '@/components/auth-shell';
import { CaptchaWidget, type CaptchaWidgetHandle } from '@/components/captcha-widget';
import { PasswordField, TextField } from '@/components/form-fields';
import { ModuleSections, type Section } from '@/components/module-sections';
import { Button } from '@/components/ui/button';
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
    social_provider_labels?: Record<string, string>;
    sections?: Section[];
};

const providerNames: Record<string, string> = {
    feishu: 'Feishu',
    dingtalk: 'DingTalk',
    wecom: 'WeCom',
    google: 'Google',
    github: 'GitHub',
    microsoft: 'Microsoft',
    oidc: 'OIDC',
};

function providerLabel(provider: string, labels?: Record<string, string>): string {
    return labels?.[provider] || providerNames[provider] || provider.charAt(0).toUpperCase() + provider.slice(1);
}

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

    const socialProviders = props.social_providers ?? [];
    const emailReady = form.data.email.trim().length > 0;
    const showAltSignIn = socialProviders.length > 0 || emailReady;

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
            <AuthShell>
                <div className="flex flex-col gap-10">
                    <header className="flex flex-col items-center gap-4 text-center">
                        {props.logo_url ? (
                            <img src={props.logo_url} alt="" className="h-14 w-14 rounded-xl object-contain" />
                        ) : null}
                        <h1 className="text-3xl font-semibold tracking-tight text-zinc-950 dark:text-zinc-50">
                            {props.name}
                        </h1>
                    </header>

                    <div>
                        <AuthNotice error={passkeyError} />
                        <form className="space-y-5" onSubmit={submit}>
                            <TextField
                                id="email"
                                label={t('Email')}
                                type="email"
                                autoComplete="username webauthn"
                                autoFocus
                                required
                                className="h-10"
                                value={form.data.email}
                                onChange={(event) => form.setData('email', event.target.value)}
                                error={form.errors.email}
                            />
                            <PasswordField
                                id="password"
                                label={t('Password')}
                                autoComplete="current-password"
                                required
                                className="h-10"
                                value={form.data.password}
                                onChange={(event) => form.setData('password', event.target.value)}
                                error={form.errors.password}
                            />
                            <div className="flex items-center justify-between gap-3">
                                <label className="flex items-center gap-2 text-sm text-zinc-500 dark:text-zinc-400">
                                    <input
                                        type="checkbox"
                                        checked={form.data.remember}
                                        onChange={(event) => form.setData('remember', event.target.checked)}
                                    />
                                    {t('Remember me')}
                                </label>
                                <Link
                                    href="/forgot-password"
                                    className="text-sm text-zinc-500 underline-offset-4 hover:text-zinc-900 hover:underline dark:text-zinc-400 dark:hover:text-zinc-100"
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
                            <Button size="lg" className="h-11 w-full text-sm" disabled={form.processing}>
                                {form.processing ? t('Signing in...') : t('Sign in')}
                            </Button>
                            {props.demo && (
                                <p className="text-xs text-zinc-400 dark:text-zinc-500">
                                    {t('Demo')}: admin@example.com / Admin123
                                </p>
                            )}
                        </form>

                        {showAltSignIn ? (
                            <div className="mt-8 space-y-3 border-t border-zinc-100 pt-8 dark:border-zinc-900">
                                {socialProviders.map((provider) => (
                                    <Button
                                        key={provider}
                                        asChild
                                        variant="outline"
                                        className="h-10 w-full border-zinc-200 bg-zinc-50 text-zinc-700 hover:bg-zinc-100 dark:border-zinc-800 dark:bg-zinc-900 dark:text-zinc-300 dark:hover:bg-zinc-800"
                                    >
                                        <a href={`/auth/${provider}/redirect`}>
                                            {t('Sign in with {provider}', {
                                                provider: t(providerLabel(provider, props.social_provider_labels)),
                                            })}
                                        </a>
                                    </Button>
                                ))}
                                {emailReady ? (
                                    <Button
                                        type="button"
                                        variant="outline"
                                        className="h-10 w-full border-zinc-200 bg-zinc-50 text-zinc-700 hover:bg-zinc-100 dark:border-zinc-800 dark:bg-zinc-900 dark:text-zinc-300 dark:hover:bg-zinc-800"
                                        disabled={passkeyBusy}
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
                                ) : null}
                            </div>
                        ) : null}
                    </div>
                </div>
                <ModuleSections page="login" sections={props.sections ?? []} />
            </AuthShell>
        </>
    );
}
