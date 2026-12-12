import { Head, router, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { AuthNotice } from '@/components/auth-notice';
import { AuthShell } from '@/components/auth-shell';
import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';

export default function MemberVerifyEmail({ email }: { email: string }) {
    const t = useT();
    const form = useForm({});

    function resend(event: FormEvent) {
        event.preventDefault();
        form.post('/members/verify-email');
    }

    return (
        <AuthShell>
            <Head title={t('Verify email')} />
            <header className="mb-6 text-center">
                <h1 className="text-xl font-semibold tracking-tight">{t('Verify email')}</h1>
                <p className="mt-2 text-sm text-muted-foreground">
                    {t('Please check your inbox for a verification link before continuing.')}
                </p>
                <p className="mt-1 text-sm text-muted-foreground">{email}</p>
            </header>
            <AuthNotice />
            <form className="grid gap-3" onSubmit={resend}>
                <Button type="submit" disabled={form.processing} className="w-full">
                    {form.processing ? t('Sending...') : t('Resend verification email')}
                </Button>
                <Button
                    type="button"
                    variant="outline"
                    className="w-full"
                    onClick={() => router.post('/members/logout')}
                >
                    {t('Sign out')}
                </Button>
            </form>
        </AuthShell>
    );
}
