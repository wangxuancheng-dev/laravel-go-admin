import { Head, Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { TextField } from '@/components/form-fields';
import { LocaleSwitcher } from '@/components/locale-switcher';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';

export default function Register({ invite }: { invite?: string }) {
    const t = useT();
    const form = useForm({
        name: '',
        email: '',
        password: '',
        password_confirmation: '',
        website: '',
        invite: invite || '',
    });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post('/register');
    }

    return (
        <>
            <Head title={t('Create account')} />
            <div className="flex min-h-screen flex-col items-center justify-center gap-4 bg-zinc-100 px-4">
                <Card className="w-full max-w-md">
                    <CardHeader>
                        <CardTitle>{t('Create account')}</CardTitle>
                        <CardDescription>{t('Register for this workspace.')}</CardDescription>
                    </CardHeader>
                    <CardContent>
                        <form className="space-y-4" onSubmit={submit}>
                            <TextField
                                id="name"
                                label={t('Name')}
                                required
                                value={form.data.name}
                                onChange={(e) => form.setData('name', e.target.value)}
                                error={form.errors.name}
                            />
                            <TextField
                                id="email"
                                label={t('Email')}
                                type="email"
                                required
                                value={form.data.email}
                                onChange={(e) => form.setData('email', e.target.value)}
                                error={form.errors.email}
                            />
                            <TextField
                                id="password"
                                label={t('Password')}
                                type="password"
                                required
                                value={form.data.password}
                                onChange={(e) => form.setData('password', e.target.value)}
                                error={form.errors.password}
                            />
                            <TextField
                                id="password_confirmation"
                                label={t('Confirm password')}
                                type="password"
                                required
                                value={form.data.password_confirmation}
                                onChange={(e) => form.setData('password_confirmation', e.target.value)}
                            />
                            <input
                                tabIndex={-1}
                                autoComplete="off"
                                className="hidden"
                                value={form.data.website}
                                onChange={(e) => form.setData('website', e.target.value)}
                                aria-hidden
                            />
                            <Button className="w-full" disabled={form.processing}>
                                {form.processing ? t('Creating...') : t('Create account')}
                            </Button>
                            <p className="text-center text-sm">
                                <Link href="/login" className="text-zinc-600 underline-offset-4 hover:underline">
                                    {t('Back to sign in')}
                                </Link>
                            </p>
                        </form>
                    </CardContent>
                </Card>
                <LocaleSwitcher />
            </div>
        </>
    );
}
