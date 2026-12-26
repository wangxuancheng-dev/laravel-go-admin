import { Link, useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { useRef, useState } from 'react';

import { AuthNotice } from '@/components/auth-notice';
import { PageTitle } from '@/components/page-title';
import { AuthLink, SiteAuthShell } from '@/components/site-shell';
import { CaptchaWidget, type CaptchaWidgetHandle } from '@/components/captcha-widget';
import { PasswordField, TextField, FieldError } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import type { AltchaChallenge } from '@/lib/altcha';
import { useT } from '@/lib/i18n';
import type { SharedProps } from '@/types';

import { PhoneCodeForm, SignInMethod } from './PhoneCodeForm';
import { SocialSignIn } from './SocialSignIn';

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
    phone_login?: boolean;
    social_providers?: string[];
};

export default function MemberLogin() {
    const { props } = usePage<LoginProps>();
    const t = useT();
    const captchaRef = useRef<CaptchaWidgetHandle>(null);
    const solvingRef = useRef(false);
    const [via, setVia] = useState(() =>
        props.phone_login && new URLSearchParams(window.location.search).get('via') === 'phone' ? 'phone' : 'email',
    );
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
        <SiteAuthShell
            title={t('Sign in')}
            description={t('Welcome back. Sign in to see your orders and account.')}
            footer={
                <>
                    {t('New here?')} <AuthLink href="/members/register">{t('Create account')}</AuthLink>
                </>
            }
        >
            <PageTitle title={t('Member sign in')} />
            <AuthNotice />
            {props.phone_login ? <SignInMethod value={via} onChange={setVia} /> : null}
            {via === 'phone' ? (
                <PhoneCodeForm
                    codeUrl="/members/phone/code"
                    submitUrl="/members/phone/login"
                    captcha={props}
                    submitLabel={t('Sign in')}
                    busyLabel={t('Signing in...')}
                    footer={
                        <p className="text-center text-xs text-muted-foreground">
                            {t('Signing in with a new number creates your account.')}
                        </p>
                    }
                />
            ) : (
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
                    <Link
                        href="/members/forgot-password"
                        className="-mt-2 justify-self-end text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"
                    >
                        {t('Forgot password?')}
                    </Link>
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
                    <FieldError message={form.errors.captcha_token} />
                    <Button type="submit" disabled={form.processing} className="w-full">
                        {form.processing ? t('Signing in...') : t('Sign in')}
                    </Button>
                </form>
            )}
            <SocialSignIn providers={props.social_providers} />
        </SiteAuthShell>
    );
}
