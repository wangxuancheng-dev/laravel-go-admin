import { Head, Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { AuthNotice } from '@/components/auth-notice';
import { AuthShell } from '@/components/auth-shell';
import { TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';
import type { SharedProps } from '@/types';

export default function MemberForgotPassword({ logo_url }: SharedProps) {
    const t = useT();
    const form = useForm({ email: '' });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post('/members/forgot-password');
    }

    return (
        <AuthShell>
            <Head title={t('Forgot password')} />
            <header className="mb-6 flex flex-col items-center gap-3 text-center">
                {logo_url ? <img src={logo_url} alt="" className="h-12 w-12 rounded-xl object-contain" /> : null}
                <h1 className="text-xl font-semibold tracking-tight">{t('Forgot password')}</h1>
            </header>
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
                <Button type="submit" disabled={form.processing} className="w-full">
                    {form.processing ? t('Sending...') : t('Email password reset link')}
                </Button>
                <p className="text-center text-sm">
                    <Link
                        href="/members/login"
                        className="text-zinc-600 underline-offset-4 hover:underline dark:text-zinc-400"
                    >
                        {t('Back to sign in')}
                    </Link>
                </p>
            </form>
        </AuthShell>
    );
}
