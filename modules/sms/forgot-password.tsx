import { useForm } from '@inertiajs/react';
import { useRef, useState, type FormEvent } from 'react';

import { CaptchaWidget, type CaptchaWidgetHandle } from '@/components/captcha-widget';
import { PasswordField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';

import { useCooldown, type CaptchaProps } from './cooldown';

export default function SmsPasswordReset({ captcha }: { captcha: CaptchaProps }) {
    const t = useT();
    const captchaRef = useRef<CaptchaWidgetHandle>(null);
    const [sent, setSent] = useState(false);
    const [cooldown, startCooldown] = useCooldown();
    const form = useForm({ phone: '', code: '', password: '', password_confirmation: '', captcha_token: '' });

    async function sendCode() {
        const captchaToken = (await captchaRef.current?.token()) ?? '';
        form.transform((data) => ({ phone: data.phone, captcha_token: captchaToken }));
        form.post('/sms/password/code', {
            preserveScroll: true,
            onSuccess: () => {
                setSent(true);
                startCooldown();
            },
            onFinish: () => captchaRef.current?.reset(),
        });
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({
            phone: data.phone,
            code: data.code,
            password: data.password,
            password_confirmation: data.password_confirmation,
        }));
        form.put('/sms/password', { onFinish: () => form.reset('password', 'password_confirmation') });
    }

    return (
        <Card className="mt-4">
            <CardHeader>
                <CardTitle>{t('Reset password with a text message')}</CardTitle>
            </CardHeader>
            <CardContent>
                <form className="space-y-4" onSubmit={submit}>
                    <TextField
                        id="sms_reset_phone"
                        label={t('Phone number')}
                        type="tel"
                        autoComplete="tel"
                        placeholder="+86 138 0013 8000"
                        value={form.data.phone}
                        onChange={(event) => form.setData('phone', event.target.value)}
                        error={form.errors.phone}
                    />
                    <CaptchaWidget
                        ref={captchaRef}
                        driver={captcha.captcha_driver}
                        siteKey={captcha.captcha_site_key}
                        challenge={captcha.captcha_challenge}
                    />
                    {form.errors.captcha_token ? (
                        <p role="alert" className="text-sm text-red-600">
                            {t(form.errors.captcha_token)}
                        </p>
                    ) : null}
                    <Button
                        type="button"
                        variant="outline"
                        className="w-full"
                        disabled={form.processing || cooldown > 0 || form.data.phone === ''}
                        onClick={sendCode}
                    >
                        {cooldown > 0 ? `${t('Resend code in')} ${cooldown}s` : t('Send code')}
                    </Button>
                    {sent ? (
                        <>
                            <TextField
                                id="sms_reset_code"
                                label={t('Code')}
                                inputMode="numeric"
                                autoComplete="one-time-code"
                                value={form.data.code}
                                onChange={(event) => form.setData('code', event.target.value)}
                                error={form.errors.code}
                            />
                            <PasswordField
                                id="sms_reset_password"
                                label={t('New password')}
                                autoComplete="new-password"
                                value={form.data.password}
                                onChange={(event) => form.setData('password', event.target.value)}
                                error={form.errors.password}
                            />
                            <PasswordField
                                id="sms_reset_password_confirmation"
                                label={t('Confirm password')}
                                autoComplete="new-password"
                                value={form.data.password_confirmation}
                                onChange={(event) => form.setData('password_confirmation', event.target.value)}
                                error={form.errors.password_confirmation}
                            />
                            <Button className="w-full" disabled={form.processing || form.data.code === ''}>
                                {form.processing ? t('Saving...') : t('Reset password')}
                            </Button>
                        </>
                    ) : null}
                </form>
            </CardContent>
        </Card>
    );
}
