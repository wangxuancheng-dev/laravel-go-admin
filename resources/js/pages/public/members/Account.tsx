import { Head, router, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { AuthNotice } from '@/components/auth-notice';
import { AuthShell } from '@/components/auth-shell';
import { PasswordField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';

type Member = {
    id: number;
    name: string;
    email: string;
    phone: string;
};

type Form = {
    name: string;
    current_password: string;
    password: string;
    password_confirmation: string;
};

export default function MemberAccount({ member }: { member: Member }) {
    const t = useT();
    const form = useForm<Form>({
        name: member.name,
        current_password: '',
        password: '',
        password_confirmation: '',
    });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put('/members/account', {
            onSuccess: () =>
                form.setData({
                    name: form.data.name,
                    current_password: '',
                    password: '',
                    password_confirmation: '',
                }),
        });
    }

    return (
        <AuthShell>
            <Head title={t('My account')} />
            <AuthNotice />
            <div className="mb-6 flex items-center justify-between gap-3">
                <h1 className="text-xl font-semibold tracking-tight">{t('My account')}</h1>
                <Button type="button" variant="outline" size="sm" onClick={() => router.post('/members/logout')}>
                    {t('Sign out')}
                </Button>
            </div>
            <p className="mb-4 text-sm text-muted-foreground">{member.email}</p>
            <form className="grid gap-4" onSubmit={submit} autoComplete="off">
                <TextField
                    id="name"
                    label={t('Name')}
                    required
                    autoComplete="name"
                    value={form.data.name}
                    onChange={(e) => form.setData('name', e.target.value)}
                    error={form.errors.name}
                />
                <PasswordField
                    id="current_password"
                    label={t('Current password')}
                    autoComplete="current-password"
                    value={form.data.current_password}
                    onChange={(e) => form.setData('current_password', e.target.value)}
                    error={form.errors.current_password}
                />
                <PasswordField
                    id="password"
                    label={t('New password')}
                    autoComplete="new-password"
                    value={form.data.password}
                    onChange={(e) => form.setData('password', e.target.value)}
                    error={form.errors.password}
                />
                <PasswordField
                    id="password_confirmation"
                    label={t('Confirm password')}
                    autoComplete="new-password"
                    value={form.data.password_confirmation}
                    onChange={(e) => form.setData('password_confirmation', e.target.value)}
                    error={form.errors.password_confirmation}
                />
                <Button type="submit" disabled={form.processing} className="w-full">
                    {t('Save')}
                </Button>
            </form>
        </AuthShell>
    );
}
