import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { AuthNotice } from '@/components/auth-notice';
import { AuthShell } from '@/components/auth-shell';
import { TextField } from '@/components/form-fields';
import { ModuleSections, type Section } from '@/components/module-sections';
import { PageTitle } from '@/components/page-title';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';

export default function ForgotPassword({ sections = [] }: { sections?: Section[] }) {
    const t = useT();
    const form = useForm({ email: '' });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post('/forgot-password');
    }

    return (
        <>
            <PageTitle title={t('Forgot password')} />
            <AuthShell showTimezone>
                <Card>
                    <CardHeader>
                        <CardTitle>{t('Forgot password')}</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <AuthNotice />
                        <form className="space-y-4" onSubmit={submit}>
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
                            <Button className="w-full" disabled={form.processing}>
                                {form.processing ? t('Sending...') : t('Email password reset link')}
                            </Button>
                            <p className="text-center text-sm">
                                <Link
                                    href="/login"
                                    className="text-zinc-600 underline-offset-4 hover:underline dark:text-zinc-400"
                                >
                                    {t('Back to sign in')}
                                </Link>
                            </p>
                        </form>
                    </CardContent>
                </Card>
                <ModuleSections page="forgot-password" sections={sections} />
            </AuthShell>
        </>
    );
}
