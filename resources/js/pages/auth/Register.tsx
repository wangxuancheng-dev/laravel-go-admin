import { Head, Link, useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { useRef } from 'react';

import { CaptchaWidget, type CaptchaWidgetHandle } from '@/components/captcha-widget';
import { TextField } from '@/components/form-fields';
import { LocaleSwitcher } from '@/components/locale-switcher';
import { ThemeSwitcher } from '@/components/theme-switcher';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import type { AltchaChallenge } from '@/lib/altcha';
import { useT } from '@/lib/i18n';
import type { SharedProps } from '@/types';

type RegisterProps = SharedProps & {
    invite?: string;
    captcha_enabled?: boolean;
    captcha_driver?: string;
    captcha_site_key?: string;
    captcha_challenge?: AltchaChallenge;
};

export default function Register() {
    const { props } = usePage<RegisterProps>();
    const t = useT();
    const captchaRef = useRef<CaptchaWidgetHandle>(null);
    const solvingRef = useRef(false);
    const form = useForm({
        name: '',
        email: '',
        password: '',
        password_confirmation: '',
        website: '',
        invite: props.invite || '',
        captcha_token: '',
    });

    async function submit(event: FormEvent) {
        event.preventDefault();
        if (solvingRef.current || form.processing) return;
        solvingRef.current = true;
        const captchaToken = (await captchaRef.current?.token()) ?? '';
        solvingRef.current = false;
        form.transform((data) => ({ ...data, captcha_token: captchaToken }));
        form.post('/register', {
            onFinish: () => captchaRef.current?.reset(),
        });
    }

    return (
        <>
            <Head title={t('Create account')} />
            <div className="flex min-h-screen flex-col items-center justify-center gap-4 bg-zinc-100 dark:bg-zinc-800 px-4">
                <Card className="w-full max-w-md">
                    <CardHeader>
                        <CardTitle>{t('Create account')}</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <form className="space-y-4" onSubmit={submit}>
                            <TextField
                                id="name"
                                label={t('Name')}
                                required
                                value={form.data.name}
                                onChange={(e) => form.setData('name', e.target.value)}
                                error={form.errors.name}
                            />
                            <TextField
                                id="email"
                                label={t('Email')}
                                type="email"
                                required
                                value={form.data.email}
                                onChange={(e) => form.setData('email', e.target.value)}
                                error={form.errors.email}
                            />
                            <TextField
                                id="password"
                                label={t('Password')}
                                type="password"
                                autoComplete="new-password"
                                required
                                value={form.data.password}
                                onChange={(e) => form.setData('password', e.target.value)}
                                error={form.errors.password}
                            />
                            <TextField
                                id="password_confirmation"
                                label={t('Confirm password')}
                                type="password"
                                autoComplete="new-password"
                                required
                                value={form.data.password_confirmation}
                                onChange={(e) => form.setData('password_confirmation', e.target.value)}
                            />
                            <input
                                tabIndex={-1}
                                autoComplete="off"
                                className="hidden"
                                value={form.data.website}
                                onChange={(e) => form.setData('website', e.target.value)}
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
                                {form.processing ? t('Creating...') : t('Create account')}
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
                    <LocaleSwitcher />
                    <ThemeSwitcher />
                </div>
            </div>
        </>
    );
}
