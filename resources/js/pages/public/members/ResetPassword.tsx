import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { PageTitle } from '@/components/page-title';
import { SiteAuthShell } from '@/components/site-shell';
import { PasswordField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';

export default function MemberResetPassword({ token, email }: { token: string; email: string }) {
    const t = useT();
    const form = useForm({
        token,
        email,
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
        <SiteAuthShell title={t('Reset password')} description={t('Choose a new password for your account.')}>
            <PageTitle title={t('Reset password')} />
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
        </SiteAuthShell>
    );
}
