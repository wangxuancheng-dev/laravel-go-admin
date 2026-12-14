import { Link, router, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { IdCheckboxes, SelectField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { ActivityHistory, type HistoryEntry, type HistoryLabels } from '@/components/activity-history';
import { Page } from '@/components/page';
import { SessionList, useDeviceName, type DeviceSession } from '@/components/session-list';
import { departmentOptions } from '@/lib/departments';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import type { Department, Role, User } from '@/types';

// Radix selects can't hold an empty value, so "no department" has its own.
const noDepartment = 'none';

export default function UserForm({
    user,
    roles,
    departments = [],
    department_required = false,
    sessions = [],
    history,
}: {
    user: User | null;
    roles: Role[];
    departments?: Department[];
    department_required?: boolean;
    sessions?: DeviceSession[];
    /** Deferred: undefined while loading; empty without logs.view. */
    history?: HistoryEntry[];
}) {
    const base = useBase();
    const can = useCan();
    const t = useT();
    const title = user ? t('Edit user') : t('New user');
    const form = useForm({
        name: user?.name ?? '',
        email: user?.email ?? '',
        password: '',
        role_ids: user?.roles?.map(({ id }) => id) ?? [],
        department: user?.department_id ? String(user.department_id) : noDepartment,
    });
    form.transform(({ department, ...data }) => ({
        ...data,
        department_id: department === noDepartment ? null : Number(department),
    }));
    useUnsavedChanges(form.isDirty && !form.processing);
    const hasTwoFactor = Boolean(user?.two_factor_confirmed_at);
    const { busy, confirmThen } = useVisitLock();
    const deviceName = useDeviceName();

    function submit(event: FormEvent) {
        event.preventDefault();
        if (form.processing) return;
        if (user) form.put(`${base}/users/${user.id}`);
        else form.post(`${base}/users`);
    }

    async function sendResetLink() {
        if (!user) return;
        await confirmThen(
            {
                title: t('Send a password reset link to {email}?', {
                    email: user.email,
                }),
                description: t('They can choose a new password from the link in the email.'),
                confirmLabel: t('Send password reset'),
            },
            (opts) => router.post(`${base}/users/${user.id}/password-reset`, {}, opts),
        );
    }

    async function clearTwoFactor() {
        if (!user) return;
        await confirmThen(
            {
                title: t('Clear two-factor for {name}?', { name: user.name }),
                description: t('They can sign in with only a password until they set it up again.'),
                confirmLabel: t('Clear two-factor'),
                destructive: true,
            },
            (opts) => router.delete(`${base}/users/${user.id}/two-factor`, opts),
        );
    }

    async function revokeSessions() {
        if (!user) return;
        await confirmThen(
            {
                title: t('Sign out all sessions for {name}?', { name: user.name }),
                description: t('Every browser and device signed in as this user is signed out.'),
                confirmLabel: t('Sign out all sessions'),
                destructive: true,
            },
            (opts) => router.post(`${base}/users/${user.id}/sessions/revoke`, {}, opts),
        );
    }

    async function signOutSession(session: DeviceSession) {
        if (!user) return;
        await confirmThen(
            {
                title: t('Sign {name} out of {device}?', { name: user.name, device: deviceName(session) }),
                description: t('That browser is signed out on its next request.'),
                confirmLabel: t('Sign out'),
                destructive: true,
            },
            (opts) => router.delete(`${base}/users/${user.id}/sessions/${session.id}`, opts),
        );
    }

    async function toggleDisabled() {
        if (!user) return;
        const disabled = Boolean(user.disabled_at);
        await confirmThen(
            disabled
                ? {
                      title: t('Enable {name}?', { name: user.name }),
                      description: t('They can sign in again with their existing password.'),
                      confirmLabel: t('Enable user'),
                  }
                : {
                      title: t('Disable {name}?', { name: user.name }),
                      description: t('They are signed out everywhere and cannot sign in again until enabled.'),
                      confirmLabel: t('Disable user'),
                      destructive: true,
                  },
            (opts) =>
                disabled
                    ? router.delete(`${base}/users/${user.id}/disable`, opts)
                    : router.post(`${base}/users/${user.id}/disable`, {}, opts),
        );
    }

    return (
        <Page title={title}>
            <div className="space-y-6">
                <Card>
                    <CardContent className="p-6">
                        <form className="max-w-2xl space-y-4" onSubmit={submit}>
                            {user?.disabled_at ? (
                                <p className="rounded-md border border-destructive/30 bg-destructive/5 px-3 py-2 text-sm text-destructive">
                                    {t('This account is disabled and cannot sign in.')}
                                </p>
                            ) : null}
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
                            {(departments.length > 0 || department_required) && (
                                <SelectField
                                    id="department"
                                    label={t('Department')}
                                    value={form.data.department}
                                    onChange={(value) => form.setData('department', value)}
                                    options={[
                                        ...(department_required ? [] : [{ value: noDepartment, label: t('None') }]),
                                        ...departmentOptions(departments),
                                    ]}
                                    error={(form.errors as Record<string, string>).department_id}
                                />
                            )}
                            <IdCheckboxes
                                label={t('Roles')}
                                options={roles}
                                selected={form.data.role_ids}
                                onChange={(ids) => form.setData('role_ids', ids)}
                                error={form.errors.role_ids}
                            />
                            <div className="flex flex-wrap gap-2">
                                <Button disabled={form.processing}>
                                    {form.processing ? t('Saving...') : t('Save')}
                                </Button>
                                {user && (
                                    <>
                                        <Button type="button" variant="outline" disabled={busy} onClick={sendResetLink}>
                                            {t('Send password reset')}
                                        </Button>
                                        <Button
                                            type="button"
                                            variant="outline"
                                            disabled={busy}
                                            onClick={revokeSessions}
                                        >
                                            {t('Sign out all sessions')}
                                        </Button>
                                        <Button
                                            type="button"
                                            variant={user.disabled_at ? 'outline' : 'destructive'}
                                            disabled={busy}
                                            onClick={toggleDisabled}
                                        >
                                            {user.disabled_at ? t('Enable user') : t('Disable user')}
                                        </Button>
                                        {hasTwoFactor && (
                                            <Button
                                                type="button"
                                                variant="outline"
                                                disabled={busy}
                                                onClick={clearTwoFactor}
                                            >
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
                {user && (
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Signed-in browsers')}</CardTitle>
                        </CardHeader>
                        <CardContent>
                            <SessionList sessions={sessions} busy={busy} onSignOut={signOutSession} />
                        </CardContent>
                    </Card>
                )}
                {user && can('logs.view') ? <ActivityHistory entries={history} labels={userHistoryLabels} /> : null}
            </div>
        </Page>
    );
}

const userHistoryLabels: HistoryLabels = {
    'PUT ': 'Edited',
    'DELETE ': 'Moved to trash',
    'POST /restore': 'Restored',
    'DELETE /force': 'Deleted permanently',
    'POST /password-reset': 'Sent a password reset',
    'DELETE /two-factor': 'Cleared two-factor',
    'POST /sessions/revoke': 'Signed out every session',
    'DELETE /sessions/{id}': 'Signed out one browser',
    'POST /disable': 'Disabled the account',
    'DELETE /disable': 'Enabled the account',
};
