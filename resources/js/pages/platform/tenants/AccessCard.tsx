import { router, usePage } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import { SecretValue } from '@/components/copy-button';
import { ComboboxField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useFormatDateTime, useT } from '@/lib/i18n';
import type { ImpersonationToken } from '@/types';

import type { TenantPage } from './tenant-page';

export type InviteRow = {
    id: number;
    code: string;
    expires_at: string;
};

/** Signs in as a tenant user, and hands out and revokes invite links. */
export function AccessCard({
    page,
    impersonation,
    tenantUsers,
    invites,
}: {
    page: TenantPage;
    impersonation?: ImpersonationToken | null;
    tenantUsers?: string[];
    invites: InviteRow[];
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const { tenant, busy, path, run, confirmThen } = page;
    const ready = tenant.status === 'ready';
    const [email, setEmail] = useState('');
    // Flash lasts one response; keep the link after the page polls.
    const flashedInvite = usePage().flash.invite_link;
    const [inviteLink, setInviteLink] = useState(flashedInvite ?? '');
    useEffect(() => {
        if (flashedInvite) setInviteLink(flashedInvite);
    }, [flashedInvite]);

    // The user list opens the tenant's database, so it loads only once the tenant is ready.
    useEffect(() => {
        if (ready && tenantUsers === undefined) router.reload({ only: ['tenant_users'] });
    }, [ready, tenantUsers]);

    async function impersonate(mode: 'token' | 'session') {
        await confirmThen(
            {
                title: t('Sign in as {email}?', { email }),
                description: t('You act with this user\'s permissions in "{name}". The access is logged.', {
                    name: tenant.name,
                }),
                confirmLabel: mode === 'session' ? t('Open session link') : t('Issue token'),
                destructive: true,
            },
            (opts) => router.post(`${path}/impersonation`, { email, mode }, opts),
        );
    }

    async function revokeInvite(invite: InviteRow) {
        await confirmThen(
            {
                title: t('Revoke invite {code}?', { code: invite.code }),
                description: t('The invite link stops working immediately.'),
                confirmLabel: t('Revoke'),
                destructive: true,
            },
            (opts) => router.delete(`${path}/invites/${invite.id}`, opts),
        );
    }

    return (
        <Card>
            <CardHeader>
                <CardTitle>{t('Impersonation')}</CardTitle>
            </CardHeader>
            <CardContent className="space-y-3">
                {impersonation?.token || impersonation?.url ? (
                    <div className="space-y-2 rounded-md border border-amber-200 bg-amber-50 p-3 text-sm">
                        <p className="font-medium">
                            {impersonation.url ? t('Open this link within 5 minutes') : t('Copy this token now')}
                        </p>
                        <SecretValue value={impersonation.url || impersonation.token || ''} />
                        <p className="text-zinc-600 dark:text-zinc-400">
                            {impersonation.email} @ {impersonation.host_hint}
                        </p>
                    </div>
                ) : null}
                {tenantUsers && tenantUsers.length > 0 ? (
                    <ComboboxField
                        id="impersonate-email"
                        label={t('Email')}
                        placeholder={t('Choose a user')}
                        disabled={!ready}
                        options={tenantUsers.map((user) => ({ value: user, label: user }))}
                        value={email}
                        onChange={setEmail}
                    />
                ) : (
                    <TextField
                        id="impersonate-email"
                        label={t('Email')}
                        type="email"
                        disabled={!ready}
                        value={email}
                        onChange={(e) => setEmail(e.target.value)}
                        placeholder="owner@acme.test"
                    />
                )}
                {!ready ? (
                    <p className="text-sm text-zinc-500 dark:text-zinc-400">
                        {t('Tenant must be ready for impersonation.')}
                    </p>
                ) : null}
                <div className="flex flex-col gap-2">
                    <Button variant="outline" disabled={busy || !email || !ready} onClick={() => impersonate('token')}>
                        {t('Issue token')}
                    </Button>
                    <Button
                        variant="outline"
                        disabled={busy || !email || !ready}
                        onClick={() => impersonate('session')}
                    >
                        {t('Open session link')}
                    </Button>
                    <Button
                        variant="outline"
                        disabled={busy}
                        onClick={() => run((opts) => router.post(`${path}/invites`, {}, opts))}
                    >
                        {t('Create invite link')}
                    </Button>
                </div>
                {inviteLink ? (
                    <div className="space-y-2 rounded-md border border-amber-200 bg-amber-50 p-3 text-sm">
                        <p className="font-medium">{t('Send this invite link to the new user')}</p>
                        <SecretValue value={inviteLink} />
                    </div>
                ) : null}
                {invites.length > 0 ? (
                    <div className="mt-4 space-y-2">
                        <p className="text-xs font-medium text-zinc-500 dark:text-zinc-400">{t('Open invites')}</p>
                        <ul className="space-y-2">
                            {invites.map((invite) => (
                                <li
                                    key={invite.id}
                                    className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-zinc-200 px-3 py-2 text-sm dark:border-zinc-800"
                                >
                                    <div className="min-w-0">
                                        <p className="truncate font-mono text-xs">{invite.code}</p>
                                        <p className="text-xs text-zinc-500 dark:text-zinc-400">
                                            {t('Expires')} {formatDateTime(invite.expires_at)}
                                        </p>
                                    </div>
                                    <Button
                                        size="sm"
                                        variant="outline"
                                        disabled={busy}
                                        onClick={() => revokeInvite(invite)}
                                    >
                                        {t('Revoke')}
                                    </Button>
                                </li>
                            ))}
                        </ul>
                    </div>
                ) : (
                    <p className="mt-3 text-xs text-zinc-500 dark:text-zinc-400">{t('No open invites.')}</p>
                )}
            </CardContent>
        </Card>
    );
}
