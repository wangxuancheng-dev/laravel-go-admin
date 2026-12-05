import { Head, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { AuthNotice } from '@/components/auth-notice';
import { LocaleSwitcher } from '@/components/locale-switcher';
import { ThemeSwitcher } from '@/components/theme-switcher';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';

export default function VerifyEmail() {
    const t = useT();
    const form = useForm({});

    function resend(event: FormEvent) {
        event.preventDefault();
        form.post('/email/verification-notification');
    }

    return (
        <>
            <Head title={t('Verify email')} />
            <div className="flex min-h-screen flex-col items-center justify-center gap-4 bg-zinc-100 dark:bg-zinc-800 px-4">
                <Card className="w-full max-w-md">
                    <CardHeader>
                        <CardTitle>{t('Verify email')}</CardTitle>
                        <CardDescription>
                            {t('Please check your inbox for a verification link before continuing.')}
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        <AuthNotice />
                        <form onSubmit={resend}>
                            <Button className="w-full" disabled={form.processing}>
                                {form.processing ? t('Sending...') : t('Resend verification email')}
                            </Button>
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
