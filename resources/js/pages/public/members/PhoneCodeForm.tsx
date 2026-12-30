import { useForm } from '@inertiajs/react';
import type { FormEvent, ReactNode } from 'react';
import { useRef, useState } from 'react';

import { CaptchaWidget, type CaptchaWidgetHandle } from '@/components/captcha-widget';
import { FieldError, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import type { AltchaChallenge } from '@/lib/altcha';
import { useCooldown } from '@/lib/cooldown';
import { useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';

export type CaptchaProps = {
    captcha_enabled?: boolean;
    captcha_driver?: string;
    captcha_site_key?: string;
    captcha_challenge?: AltchaChallenge;
};

/**
 * A phone number with a texted code: sign-in (codeUrl and submitUrl are the
 * public routes, behind the captcha) or putting a number on the account.
 */
export function PhoneCodeForm({
    codeUrl,
    submitUrl,
    method = 'post',
    captcha,
    submitLabel,
    busyLabel,
    footer,
}: {
    codeUrl: string;
    submitUrl: string;
    method?: 'post' | 'put';
    captcha?: CaptchaProps;
    submitLabel: string;
    busyLabel: string;
    footer?: ReactNode;
}) {
    const t = useT();
    const captchaRef = useRef<CaptchaWidgetHandle>(null);
    const [sent, setSent] = useState(false);
    const [cooldown, startCooldown] = useCooldown();
    const form = useForm({ phone: '', code: '', website: '' });

    async function sendCode() {
        const captchaToken = (await captchaRef.current?.token()) ?? '';
        form.transform((data) => ({ phone: data.phone, website: data.website, captcha_token: captchaToken }));
        form.post(codeUrl, {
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
        form.transform((data) => ({ phone: data.phone, code: data.code }));
        form.submit(method, submitUrl, { preserveScroll: true, onFinish: () => form.reset('code') });
    }

    return (
        <form className="grid gap-4" onSubmit={submit} autoComplete="on">
            <div className="grid gap-2">
                <div className="flex items-end gap-2">
                    <div className="flex-1">
                        <TextField
                            id="phone"
                            label={t('Phone number')}
                            type="tel"
                            autoComplete="tel"
                            placeholder="+86 138 0013 8000"
                            required
                            value={form.data.phone}
                            onChange={(e) => form.setData('phone', e.target.value)}
                        />
                    </div>
                    <Button
                        type="button"
                        variant="outline"
                        className="w-32 shrink-0 tabular-nums"
                        disabled={form.processing || cooldown > 0 || form.data.phone === ''}
                        onClick={sendCode}
                    >
                        {cooldown > 0 ? `${cooldown}s` : sent ? t('Resend') : t('Send code')}
                    </Button>
                </div>
                <FieldError message={form.errors.phone} />
            </div>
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
            {captcha?.captcha_enabled ? (
                <CaptchaWidget
                    ref={captchaRef}
                    driver={captcha.captcha_driver}
                    siteKey={captcha.captcha_site_key}
                    challenge={captcha.captcha_challenge}
                />
            ) : null}
            <FieldError message={(form.errors as Record<string, string | undefined>).captcha_token} />
            <TextField
                id="code"
                label={t('Verification code')}
                inputMode="numeric"
                autoComplete="one-time-code"
                maxLength={12}
                required
                value={form.data.code}
                onChange={(e) => form.setData('code', e.target.value)}
                error={form.errors.code}
            />
            <Button type="submit" className="w-full" disabled={form.processing || !sent || form.data.code === ''}>
                {form.processing ? busyLabel : submitLabel}
            </Button>
            {footer}
        </form>
    );
}

/** The email / phone switch above the sign-in forms. */
export function SignInMethod({ value, onChange }: { value: string; onChange: (value: string) => void }) {
    const t = useT();
    const options = [
        { id: 'email', label: t('Email') },
        { id: 'phone', label: t('Phone number') },
    ];
    return (
        <div role="tablist" className="mb-6 grid grid-cols-2 rounded-lg bg-zinc-100 p-1 dark:bg-white/5">
            {options.map((option) => (
                <button
                    key={option.id}
                    type="button"
                    role="tab"
                    aria-selected={value === option.id}
                    onClick={() => onChange(option.id)}
                    className={cn(
                        'rounded-md px-3 py-1.5 text-sm font-medium transition-all',
                        value === option.id
                            ? 'bg-white text-foreground shadow-sm dark:bg-zinc-800'
                            : 'text-muted-foreground hover:text-foreground',
                    )}
                >
                    {option.label}
                </button>
            ))}
        </div>
    );
}
