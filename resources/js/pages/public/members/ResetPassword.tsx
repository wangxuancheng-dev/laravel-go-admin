import { Head, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { AuthShell } from '@/components/auth-shell';
import { PasswordField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';
import type { SharedProps } from '@/types';

export default function MemberResetPassword({
    token,
    email,
    logo_url,
}: SharedProps & { token: string; email: string }) {
    const t = useT();
    const form = useForm({
        token,
        email: email ?? '',
        password: '',
        password_confirmation: '',
    });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post('/members/reset-password', {
            onFinish: () => form.reset('password', 'password_confirmation'),
        });
    }

    return (
        <AuthShell>
            <Head title={t('Reset password')} />
            <header className="mb-6 flex flex-col items-center gap-3 text-center">
                {logo_url ? <img src={logo_url} alt="" className="h-12 w-12 rounded-xl object-contain" /> : null}
                <h1 className="text-xl font-semibold tracking-tight">{t('Reset password')}</h1>
            </header>
            <form className="grid gap-4" onSubmit={submit} autoComplete="on">
                <TextField
                    id="email"
                    label={t('Email')}
                    type="email"
                    autoComplete="username"
                    required
                    readOnly
                    value={form.data.email}
                    onChange={(e) => form.setData('email', e.target.value)}
                    error={form.errors.email}
                />
                <PasswordField
                    id="password"
                    label={t('Password')}
                    autoComplete="new-password"
                    required
                    autoFocus
                    value={form.data.password}
                    onChange={(e) => form.setData('password', e.target.value)}
                    hint={t('At least 8 characters with upper, lower, and a number.')}
                    error={form.errors.password}
                />
                <PasswordField
                    id="password_confirmation"
                    label={t('Confirm password')}
                    autoComplete="new-password"
                    required
                    value={form.data.password_confirmation}
                    onChange={(e) => form.setData('password_confirmation', e.target.value)}
                    error={form.errors.password_confirmation}
                />
                <Button type="submit" disabled={form.processing} className="w-full">
                    {form.processing ? t('Saving...') : t('Reset password')}
                </Button>
            </form>
        </AuthShell>
    );
}
