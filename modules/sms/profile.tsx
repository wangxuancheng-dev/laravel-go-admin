import { router, useForm } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';

import { useCooldown } from '@/lib/cooldown';

type SmsPhone = { phone: string; has_phone: boolean; login: boolean };

export default function SmsPhoneForm({ phone, has_phone, login }: SmsPhone) {
    const t = useT();
    const base = useBase();
    const [sent, setSent] = useState(false);
    const [cooldown, startCooldown] = useCooldown();
    const form = useForm({ phone: '', code: '' });

    function sendCode() {
        form.transform((data) => ({ phone: data.phone }));
        form.post(`${base}/profile/phone/code`, {
            preserveScroll: true,
            onSuccess: () => {
                setSent(true);
                startCooldown();
            },
        });
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => data);
        form.put(`${base}/profile/phone`, {
            preserveScroll: true,
            onSuccess: () => {
                setSent(false);
                form.reset();
            },
        });
    }

    return (
        <Card className="mt-6">
            <CardHeader>
                <CardTitle>{t('Phone number')}</CardTitle>
            </CardHeader>
            <CardContent className="max-w-xl space-y-4">
                {has_phone ? (
                    <div className="flex items-center justify-between gap-3 text-sm">
                        <span>{phone}</span>
                        <Button
                            type="button"
                            variant="outline"
                            onClick={() => router.delete(`${base}/profile/phone`, { preserveScroll: true })}
                        >
                            {t('Remove')}
                        </Button>
                    </div>
                ) : null}
                <form className="space-y-4" autoComplete="off" onSubmit={submit}>
                    <TextField
                        id="sms_profile_phone"
                        label={has_phone ? t('New phone number') : t('Phone number')}
                        type="tel"
                        autoComplete="tel"
                        placeholder="+86 138 0013 8000"
                        hint={login ? t('Used to sign in with a text message.') : undefined}
                        value={form.data.phone}
                        onChange={(event) => form.setData('phone', event.target.value)}
                        error={form.errors.phone}
                    />
                    <Button
                        type="button"
                        variant="outline"
                        disabled={form.processing || cooldown > 0 || form.data.phone === ''}
                        onClick={sendCode}
                    >
                        {cooldown > 0 ? `${t('Resend code in')} ${cooldown}s` : t('Send code')}
                    </Button>
                    {sent ? (
                        <>
                            <TextField
                                id="sms_profile_code"
                                label={t('Verification code')}
                                inputMode="numeric"
                                autoComplete="one-time-code"
                                value={form.data.code}
                                onChange={(event) => form.setData('code', event.target.value)}
                                error={form.errors.code}
                            />
                            <Button disabled={form.processing || form.data.code === ''}>
                                {form.processing ? t('Saving...') : t('Save')}
                            </Button>
                        </>
                    ) : null}
                </form>
            </CardContent>
        </Card>
    );
}
