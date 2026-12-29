import { router, useForm } from '@inertiajs/react';
import { MailCheck } from 'lucide-react';
import type { FormEvent } from 'react';

import { AuthNotice } from '@/components/auth-notice';
import { PageTitle } from '@/components/page-title';
import { SiteAuthShell } from '@/components/site-shell';
import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';

import { DeleteAccount } from './DeleteAccount';

export default function MemberVerifyEmail({ email }: { email: string }) {
    const t = useT();
    const form = useForm({});

    function resend(event: FormEvent) {
        event.preventDefault();
        form.post('/members/verify-email');
    }

    return (
        <SiteAuthShell
            title={t('Check your inbox')}
            description={
                <>
                    {t('We sent a verification link to')} <span className="font-medium text-foreground">{email}</span>
                </>
            }
        >
            <PageTitle title={t('Verify email')} />
            <div className="mb-6 flex size-12 items-center justify-center rounded-2xl bg-primary/10 text-primary">
                <MailCheck className="size-6" />
            </div>
            <AuthNotice />
            <form className="grid gap-3" onSubmit={resend}>
                <Button type="submit" disabled={form.processing} className="w-full">
                    {form.processing ? t('Sending...') : t('Resend verification email')}
                </Button>
                <Button type="button" variant="ghost" className="w-full" onClick={() => router.post('/members/logout')}>
                    {t('Sign out')}
                </Button>
            </form>
            {/* Only a member who signed up with an email and password waits here. */}
            <DeleteAccount hasPassword className="mt-3 w-full text-muted-foreground" />
        </SiteAuthShell>
    );
}
