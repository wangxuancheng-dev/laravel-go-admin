import { useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { useRef } from 'react';

import { AuthNotice } from '@/components/auth-notice';
import { PageTitle } from '@/components/page-title';
import { AuthLink, SiteAuthShell } from '@/components/site-shell';
import { CaptchaWidget, type CaptchaWidgetHandle } from '@/components/captcha-widget';
import { TextField, FieldError } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import type { AltchaChallenge } from '@/lib/altcha';
import { useT } from '@/lib/i18n';
import type { SharedProps } from '@/types';

type ForgotProps = SharedProps & {
    captcha_enabled?: boolean;
    captcha_driver?: string;
    captcha_site_key?: string;
    captcha_challenge?: AltchaChallenge;
};

export default function MemberForgotPassword() {
    const { props } = usePage<ForgotProps>();
    const t = useT();
    const captchaRef = useRef<CaptchaWidgetHandle>(null);
    const solvingRef = useRef(false);
    const form = useForm({ email: '', website: '', captcha_token: '' });

    async function submit(event: FormEvent) {
        event.preventDefault();
        if (solvingRef.current || form.processing) return;
        solvingRef.current = true;
        const captchaToken = (await captchaRef.current?.token()) ?? '';
        solvingRef.current = false;
        form.transform((data) => ({ ...data, captcha_token: captchaToken }));
        form.post('/members/forgot-password', {
            onFinish: () => captchaRef.current?.reset(),
        });
    }

    return (
        <SiteAuthShell
            title={t('Forgot password')}
            description={t('Enter your email and we will send you a link to choose a new password.')}
            footer={<AuthLink href="/members/login">{t('Back to sign in')}</AuthLink>}
        >
            <PageTitle title={t('Forgot password')} />
            <AuthNotice />
            <form className="grid gap-4" onSubmit={submit} autoComplete="on">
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
                    {form.processing ? t('Sending...') : t('Email password reset link')}
                </Button>
            </form>
        </SiteAuthShell>
    );
}
