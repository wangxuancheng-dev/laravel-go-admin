import { Head, Link, useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { useRef } from 'react';

import { AuthNotice } from '@/components/auth-notice';
import { AuthShell } from '@/components/auth-shell';
import { CaptchaWidget, type CaptchaWidgetHandle } from '@/components/captcha-widget';
import { PasswordField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import type { AltchaChallenge } from '@/lib/altcha';
import { useT } from '@/lib/i18n';
import type { SharedProps } from '@/types';

type Form = {
    email: string;
    password: string;
    website: string;
    captcha_token: string;
};

type LoginProps = SharedProps & {
    captcha_enabled?: boolean;
    captcha_driver?: string;
    captcha_site_key?: string;
    captcha_challenge?: AltchaChallenge;
};

export default function MemberLogin() {
    const { props } = usePage<LoginProps>();
    const t = useT();
    const captchaRef = useRef<CaptchaWidgetHandle>(null);
    const solvingRef = useRef(false);
    const form = useForm<Form>({
        email: '',
        password: '',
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
        form.post('/members/login', {
            onFinish: () => {
                form.reset('password');
                captchaRef.current?.reset();
            },
        });
    }

    return (
        <AuthShell>
            <Head title={t('Member sign in')} />
            <header className="mb-6 flex flex-col items-center gap-3 text-center">
                {props.logo_url ? (
                    <img src={props.logo_url} alt="" className="h-12 w-12 rounded-xl object-contain" />
                ) : null}
                <h1 className="text-xl font-semibold tracking-tight">{t('Member sign in')}</h1>
            </header>
            <AuthNotice />
            <form className="grid gap-4" onSubmit={submit} autoComplete="on">
                <TextField
                    id="email"
                    label={t('Email')}
                    type="email"
                    autoComplete="username"
                    required
                    value={form.data.email}
                    onChange={(e) => form.setData('email', e.target.value)}
                    error={form.errors.email}
                />
                <PasswordField
                    id="password"
                    label={t('Password')}
                    autoComplete="current-password"
                    required
                    value={form.data.password}
                    onChange={(e) => form.setData('password', e.target.value)}
                    error={form.errors.password}
                />
                <input
                    type="text"
                    name="website"
                    value={form.data.website}
                    onChange={(e) => form.setData('website', e.target.value)}
                    tabIndex={-1}
                    autoComplete="off"
                    className="hidden"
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
                <Button type="submit" disabled={form.processing} className="w-full">
                    {form.processing ? t('Signing in...') : t('Sign in')}
                </Button>
                <p className="flex flex-col items-center gap-2 text-center text-sm">
                    <Link
                        href="/members/forgot-password"
                        className="text-zinc-600 underline-offset-4 hover:underline dark:text-zinc-400"
                    >
                        {t('Forgot password')}
                    </Link>
                    <Link
                        href="/members/register"
                        className="text-zinc-600 underline-offset-4 hover:underline dark:text-zinc-400"
                    >
                        {t('Create account')}
                    </Link>
                </p>
            </form>
        </AuthShell>
    );
}
