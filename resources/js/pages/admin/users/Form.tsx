import { Link, router, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { IdCheckboxes, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Page } from '@/components/page';
import { useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';
import type { Role, User } from '@/types';

export default function UserForm({ user, roles }: { user: User | null; roles: Role[] }) {
    const base = useBase();
    const t = useT();
    const title = user ? t('Edit user') : t('New user');
    const form = useForm({
        name: user?.name ?? '',
        email: user?.email ?? '',
        password: '',
        role_ids: user?.roles?.map(({ id }) => id) ?? [],
    });
    const hasTwoFactor = Boolean(user?.two_factor_confirmed_at);

    function submit(event: FormEvent) {
        event.preventDefault();
        if (user) form.put(`${base}/users/${user.id}`);
        else form.post(`${base}/users`);
    }

    function sendResetLink() {
        if (!user) return;
        router.post(`${base}/users/${user.id}/password-reset`, {}, { preserveScroll: true });
    }

    function clearTwoFactor() {
        if (!user) return;
        router.delete(`${base}/users/${user.id}/two-factor`, { preserveScroll: true });
    }

    function revokeSessions() {
        if (!user) return;
        router.post(`${base}/users/${user.id}/sessions/revoke`, {}, { preserveScroll: true });
    }

    return (
        <Page title={title}>
            <Card>
                <CardContent className="p-6">
                    <form className="max-w-2xl space-y-4" onSubmit={submit}>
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
                            label={user ? t('New password (leave blank to keep current)') : t('Password')}
                            type="password"
                            autoComplete="new-password"
                            required={!user}
                            value={form.data.password}
                            onChange={(e) => form.setData('password', e.target.value)}
                            hint={t('At least 8 characters with upper, lower, and a number.')}
                            error={form.errors.password}
                        />
                        <IdCheckboxes
                            label={t('Roles')}
                            options={roles ?? []}
                            selected={form.data.role_ids}
                            onChange={(ids) => form.setData('role_ids', ids)}
                            error={form.errors.role_ids}
                        />
                        <div className="flex flex-wrap gap-2">
                            <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                            {user && (
                                <>
                                    <Button type="button" variant="outline" onClick={sendResetLink}>
                                        {t('Send password reset')}
                                    </Button>
                                    <Button type="button" variant="outline" onClick={revokeSessions}>
                                        {t('Sign out all sessions')}
                                    </Button>
                                    {hasTwoFactor && (
                                        <Button type="button" variant="outline" onClick={clearTwoFactor}>
                                            {t('Clear two-factor')}
                                        </Button>
                                    )}
                                </>
                            )}
                            <Button asChild variant="outline">
                                <Link href={`${base}/users`}>{t('Cancel')}</Link>
                            </Button>
                        </div>
                    </form>
                </CardContent>
            </Card>
        </Page>
    );
}
