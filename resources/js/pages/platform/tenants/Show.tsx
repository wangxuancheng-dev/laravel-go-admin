import { Link, router, usePage, usePoll } from '@inertiajs/react';
import { useEffect, useState, type ReactNode } from 'react';

import { Combobox } from '@/components/combobox';
import { useConfirm } from '@/components/confirm-dialog';
import { SecretValue } from '@/components/copy-button';
import { TenantStatusBadge } from '@/components/tenant-status-badge';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { Page } from '@/components/page';
import { useUnsavedChanges } from '@/lib/form-guards';
import { formatBytes, useFormatDateTime, useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';
import type {
    BackupPolicy,
    ImpersonationToken,
    Tenant,
    TenantBackup,
    TenantOperation,
    TenantOperationKind,
} from '@/types';

type InviteRow = {
    id: number;
    code: string;
    expires_at: string;
};

type Props = {
    tenant: Tenant;
    database_url: string;
    operations: TenantOperation[];
    invites?: InviteRow[];
    backups: TenantBackup[];
    backup_policy: BackupPolicy;
    plans: string[];
    features?: string[];
    impersonation?: ImpersonationToken | null;
    tenant_users?: string[];
};

const kindLabels: Record<TenantOperationKind, string> = {
    migrate: 'Migrate',
    backup: 'Back up',
    restore: 'Restore',
    delete: 'Delete',
};

function OperationStatus({ status }: { status: TenantOperation['status'] }) {
    const t = useT();
    if (status === 'succeeded') return <Badge variant="success">{t('Succeeded')}</Badge>;
    if (status === 'failed') return <Badge className="border-transparent bg-red-100 text-red-800">{t('Failed')}</Badge>;
    return (
        <Badge variant="secondary" className="gap-1">
            <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-zinc-500" />
            {status === 'queued' ? t('Queued') : t('Running')}
        </Badge>
    );
}

export default function TenantShow({
    tenant,
    database_url,
    operations,
    invites = [],
    backups,
    backup_policy,
    plans,
    features = [],
    impersonation,
    tenant_users,
}: Props) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const confirm = useConfirm();
    const manage = useCan()('platform.tenants.manage');
    const [busy, setBusy] = useState(false);
    const [plan, setPlan] = useState(tenant.plan || 'free');
    const [impersonateEmail, setImpersonateEmail] = useState('');
    // Flash lasts one response; keep the link after the page polls.
    const flashedInvite = usePage().flash.invite_link;
    const [inviteLink, setInviteLink] = useState(flashedInvite ?? '');
    useEffect(() => {
        if (flashedInvite) setInviteLink(flashedInvite);
    }, [flashedInvite]);
    const path = `/platform/tenants/${tenant.id}`;
    const options = { preserveScroll: true, onStart: () => setBusy(true), onFinish: () => setBusy(false) };
    const active = operations.some((op) => op.status === 'queued' || op.status === 'running');
    const suspended = tenant.status === 'suspended';
    const locked = busy || active;
    const canBackup = features.includes('backups');
    const canImpersonate = features.includes('impersonation');

    useEffect(() => {
        setPlan(tenant.plan || 'free');
    }, [tenant.plan]);

    // Operations run on a queue worker; refresh while one is unfinished.
    const poll = usePoll(
        3000,
        { only: ['tenant', 'operations', 'invites', 'backups', 'database_url', 'impersonation', 'plans', 'features'] },
        { autoStart: false },
    );
    useEffect(() => {
        if (active) poll.start();
        else poll.stop();
        return poll.stop;
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [active]);

    const operate = (kind: TenantOperationKind, backup = '') =>
        router.post(`${path}/operations`, { kind, backup }, options);

    // The user list opens the tenant's database, so it loads only when the picker can be used.
    const pickUsers = manage && canImpersonate && tenant.status === 'ready';
    useEffect(() => {
        if (pickUsers && tenant_users === undefined) router.reload({ only: ['tenant_users'] });
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [pickUsers]);

    async function migrate() {
        if (
            await confirm({
                title: t('Run migrations for "{name}"?', { name: tenant.name }),
                description: t('Pending schema changes are applied to its database. Take a backup first if unsure.'),
                confirmLabel: t('Run migrations'),
            })
        ) {
            operate('migrate');
        }
    }

    async function resume() {
        if (
            await confirm({
                title: t('Resume "{name}"?', { name: tenant.name }),
                description: t('Its users can sign in again and queued jobs continue.'),
                confirmLabel: t('Resume'),
            })
        ) {
            router.delete(`${path}/suspension`, options);
        }
    }

    async function revokeInvite(invite: InviteRow) {
        if (
            await confirm({
                title: t('Revoke invite {code}?', { code: invite.code }),
                description: t('The invite link stops working immediately.'),
                confirmLabel: t('Revoke'),
                destructive: true,
            })
        ) {
            router.delete(`${path}/invites/${invite.id}`, options);
        }
    }

    async function suspend() {
        if (
            await confirm({
                title: t('Suspend "{name}"?', { name: tenant.name }),
                description: t('Its users lose access until you resume it. Queued jobs wait.'),
                confirmLabel: t('Suspend'),
                destructive: true,
            })
        ) {
            router.post(`${path}/suspension`, {}, options);
        }
    }

    async function restore(backup: TenantBackup) {
        if (
            await confirm({
                title: t('Restore {backup}?', { backup: backup.name }),
                description: t("All of {name}'s current data is replaced by this backup.", { name: tenant.name }),
                confirmLabel: t('Restore'),
                destructive: true,
            })
        ) {
            operate('restore', backup.name);
        }
    }

    async function destroy() {
        if (
            await confirm({
                title: t('Delete "{name}"?', { name: tenant.name }),
                description: t('The tenant, its domains and its database are removed. A final backup is kept.'),
                confirmLabel: t('Delete tenant'),
                destructive: true,
                requireText: tenant.code,
            })
        ) {
            operate('delete');
        }
    }

    const [editName, setEditName] = useState(tenant.name);
    const [editDomains, setEditDomains] = useState((tenant.domains ?? []).map((d) => d.host).join('\n'));

    const savedDomains = (tenant.domains ?? []).map((d) => d.host).join('\n');
    useUnsavedChanges(editName !== tenant.name || editDomains.trim() !== savedDomains);

    useEffect(() => {
        setEditName(tenant.name);
        setEditDomains((tenant.domains ?? []).map((d) => d.host).join('\n'));
    }, [tenant.name, tenant.domains]);

    const details: [string, ReactNode][] = [
        [t('Code'), <span className="font-mono">{tenant.code}</span>],
        [t('Status'), <TenantStatusBadge status={tenant.status} />],
        [t('Plan'), t(tenant.plan || 'free')],
        [t('Database'), <span className="font-mono text-xs">{database_url}</span>],
        [t('Last migrated'), formatDateTime(tenant.migrated_at)],
        [t('Created'), formatDateTime(tenant.created_at)],
    ];

    function saveProfile() {
        router.put(
            path,
            {
                name: editName.trim(),
                domains: editDomains
                    .split('\n')
                    .map((line) => line.trim().toLowerCase())
                    .filter(Boolean),
            },
            options,
        );
    }

    const policy = [
        t('Stored on the {disk} disk', { disk: backup_policy.disk }),
        backup_policy.keep > 0 ? t('keeping the newest {count}', { count: backup_policy.keep }) : t('keeping all'),
        backup_policy.daily ? t('backed up daily') : t('no daily backup'),
        backup_policy.encrypt ? t('encrypted at rest') : t('not app-encrypted'),
    ].join(t(', '));

    async function savePlan() {
        if (
            await confirm({
                title: t('Change the plan of "{name}" to {plan}?', { name: tenant.name, plan: t(plan) }),
                description: t('Features not included in the new plan are turned off right away.'),
                confirmLabel: t('Save plan'),
            })
        ) {
            router.put(`${path}/plan`, { plan }, options);
        }
    }

    async function issueImpersonation(mode: 'token' | 'session' = 'token') {
        if (
            await confirm({
                title: t('Sign in as {email}?', { email: impersonateEmail }),
                description: t('You act with this user\'s permissions in "{name}". The access is logged.', {
                    name: tenant.name,
                }),
                confirmLabel: mode === 'session' ? t('Open session link') : t('Issue token'),
                destructive: true,
            })
        ) {
            router.post(`${path}/impersonation`, { email: impersonateEmail, mode }, options);
        }
    }

    function createInvite() {
        router.post(`${path}/invites`, {}, options);
    }

    return (
        <Page
            title={tenant.name}
            actions={
                <Button asChild variant="outline">
                    <Link href="/platform/tenants">{t('All tenants')}</Link>
                </Button>
            }
        >
            <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_22rem]">
                <div className="space-y-6">
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Tenant details')}</CardTitle>
                        </CardHeader>
                        <CardContent className="space-y-4">
                            <dl className="space-y-3 text-sm">
                                {details.map(([label, value]) => (
                                    <div key={label} className="grid gap-1 sm:grid-cols-[9rem_1fr]">
                                        <dt className="font-medium text-zinc-500">{label}</dt>
                                        <dd className="break-all">{value}</dd>
                                    </div>
                                ))}
                            </dl>
                            {manage ? (
                                <div className="space-y-3 border-t border-zinc-100 pt-4">
                                    <div className="space-y-1">
                                        <Label htmlFor="tenant-name">{t('Name')}</Label>
                                        <Input
                                            id="tenant-name"
                                            value={editName}
                                            disabled={busy}
                                            onChange={(e) => setEditName(e.target.value)}
                                        />
                                    </div>
                                    <div className="space-y-1">
                                        <Label htmlFor="tenant-domains">{t('Domains')}</Label>
                                        <textarea
                                            id="tenant-domains"
                                            className="min-h-24 w-full rounded-md border border-zinc-200 bg-white px-3 py-2 font-mono text-sm"
                                            value={editDomains}
                                            disabled={busy}
                                            onChange={(e) => setEditDomains(e.target.value)}
                                            placeholder={t('Custom domains (optional, one per line)')}
                                        />
                                    </div>
                                    <Button size="sm" disabled={busy || !editName.trim()} onClick={saveProfile}>
                                        {t('Save profile')}
                                    </Button>
                                </div>
                            ) : null}
                        </CardContent>
                    </Card>

                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Backups')}</CardTitle>
                            <CardDescription>{policy}</CardDescription>
                        </CardHeader>
                        <CardContent>
                            {backups.length === 0 ? (
                                <p className="text-sm text-zinc-500">{t('No backups yet.')}</p>
                            ) : (
                                <div className="overflow-x-auto">
                                    <Table>
                                        <TableHeader>
                                            <TableRow>
                                                <TableHead>{t('Name')}</TableHead>
                                                <TableHead>{t('Size')}</TableHead>
                                                <TableHead>{t('Written')}</TableHead>
                                                {manage && <TableHead />}
                                            </TableRow>
                                        </TableHeader>
                                        <TableBody>
                                            {backups.map((backup) => (
                                                <TableRow key={backup.name}>
                                                    <TableCell className="font-mono text-xs">{backup.name}</TableCell>
                                                    <TableCell>{formatBytes(backup.size)}</TableCell>
                                                    <TableCell>{formatDateTime(backup.created_at)}</TableCell>
                                                    {manage && (
                                                        <TableCell className="text-right">
                                                            <Button
                                                                size="sm"
                                                                variant="outline"
                                                                disabled={locked || !suspended || !canBackup}
                                                                title={
                                                                    !canBackup
                                                                        ? t('Backups are not enabled for this plan.')
                                                                        : suspended
                                                                          ? undefined
                                                                          : t('Suspend the tenant first.')
                                                                }
                                                                onClick={() => restore(backup)}
                                                            >
                                                                {t('Restore')}
                                                            </Button>
                                                        </TableCell>
                                                    )}
                                                </TableRow>
                                            ))}
                                        </TableBody>
                                    </Table>
                                </div>
                            )}
                        </CardContent>
                    </Card>

                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Operations')}</CardTitle>
                        </CardHeader>
                        <CardContent>
                            {operations.length === 0 ? (
                                <p className="text-sm text-zinc-500">{t('No operations yet.')}</p>
                            ) : (
                                <div className="overflow-x-auto">
                                    <Table>
                                        <TableHeader>
                                            <TableRow>
                                                <TableHead>{t('Operation')}</TableHead>
                                                <TableHead>{t('Status')}</TableHead>
                                                <TableHead>{t('By')}</TableHead>
                                                <TableHead>{t('Queued')}</TableHead>
                                                <TableHead>{t('Finished')}</TableHead>
                                                <TableHead>{t('Result')}</TableHead>
                                            </TableRow>
                                        </TableHeader>
                                        <TableBody>
                                            {operations.map((op) => (
                                                <TableRow key={op.id}>
                                                    <TableCell>{t(kindLabels[op.kind])}</TableCell>
                                                    <TableCell>
                                                        <OperationStatus status={op.status} />
                                                    </TableCell>
                                                    <TableCell>{op.operator_name || t('System')}</TableCell>
                                                    <TableCell>{formatDateTime(op.created_at)}</TableCell>
                                                    <TableCell>{formatDateTime(op.finished_at)}</TableCell>
                                                    <TableCell className="max-w-md text-xs break-words">
                                                        {op.message || '-'}
                                                    </TableCell>
                                                </TableRow>
                                            ))}
                                        </TableBody>
                                    </Table>
                                </div>
                            )}
                        </CardContent>
                    </Card>
                </div>

                {manage && (
                    <div className="space-y-6">
                        <Card>
                            <CardHeader>
                                <CardTitle>{t('Plan')}</CardTitle>
                                <CardDescription>{t('Controls feature flags for this tenant.')}</CardDescription>
                            </CardHeader>
                            <CardContent className="space-y-3">
                                <div className="space-y-2">
                                    <Label htmlFor="plan">{t('Plan')}</Label>
                                    <Combobox
                                        id="plan"
                                        options={plans.map((name) => ({ value: name, label: t(name) }))}
                                        value={plan}
                                        onChange={setPlan}
                                    />
                                </div>
                                <Button disabled={busy || plan === (tenant.plan || 'free')} onClick={savePlan}>
                                    {t('Save plan')}
                                </Button>
                            </CardContent>
                        </Card>

                        <Card>
                            <CardHeader>
                                <CardTitle>{t('Impersonation')}</CardTitle>
                                <CardDescription>
                                    {t('Issue a one-hour API token for a tenant user (pro+ plans).')}
                                </CardDescription>
                            </CardHeader>
                            <CardContent className="space-y-3">
                                {impersonation?.token || impersonation?.url ? (
                                    <div className="space-y-2 rounded-md border border-amber-200 bg-amber-50 p-3 text-sm">
                                        <p className="font-medium">
                                            {impersonation.url
                                                ? t('Open this link within 5 minutes')
                                                : t('Copy this token now')}
                                        </p>
                                        <SecretValue value={impersonation.url || impersonation.token || ''} />
                                        <p className="text-zinc-600">
                                            {impersonation.email} @ {impersonation.host_hint}
                                        </p>
                                    </div>
                                ) : null}
                                <div className="space-y-2">
                                    <Label htmlFor="impersonate-email">{t('Email')}</Label>
                                    {tenant_users && tenant_users.length > 0 ? (
                                        <Combobox
                                            id="impersonate-email"
                                            placeholder={t('Choose a user')}
                                            disabled={!canImpersonate}
                                            options={tenant_users.map((email) => ({ value: email, label: email }))}
                                            value={impersonateEmail}
                                            onChange={setImpersonateEmail}
                                        />
                                    ) : (
                                        <Input
                                            id="impersonate-email"
                                            type="email"
                                            value={impersonateEmail}
                                            onChange={(e) => setImpersonateEmail(e.target.value)}
                                            placeholder="owner@acme.test"
                                        />
                                    )}
                                </div>
                                {!canImpersonate ? (
                                    <p className="text-sm text-zinc-500">
                                        {t('Impersonation is not enabled for this plan.')}
                                    </p>
                                ) : null}
                                <div className="flex flex-col gap-2">
                                    <Button
                                        variant="outline"
                                        disabled={busy || !impersonateEmail || !canImpersonate}
                                        onClick={() => issueImpersonation('token')}
                                    >
                                        {t('Issue token')}
                                    </Button>
                                    <Button
                                        variant="outline"
                                        disabled={busy || !impersonateEmail || !canImpersonate}
                                        onClick={() => issueImpersonation('session')}
                                    >
                                        {t('Open session link')}
                                    </Button>
                                    <Button variant="outline" disabled={busy} onClick={createInvite}>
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
                                        <p className="text-xs font-medium text-zinc-500">{t('Open invites')}</p>
                                        <ul className="space-y-2">
                                            {invites.map((invite) => (
                                                <li
                                                    key={invite.id}
                                                    className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-zinc-200 px-3 py-2 text-sm"
                                                >
                                                    <div className="min-w-0">
                                                        <p className="truncate font-mono text-xs">{invite.code}</p>
                                                        <p className="text-xs text-zinc-500">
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
                                    <p className="mt-3 text-xs text-zinc-500">{t('No open invites.')}</p>
                                )}
                            </CardContent>
                        </Card>

                        <Card>
                            <CardHeader>
                                <CardTitle>{t('Maintenance')}</CardTitle>
                                <CardDescription>
                                    {active
                                        ? t('An operation is running; actions unlock when it finishes.')
                                        : t('Operations run on the queue, one at a time.')}
                                </CardDescription>
                            </CardHeader>
                            <CardContent className="flex flex-col gap-2">
                                <Button disabled={locked} onClick={migrate}>
                                    {t('Run migrations')}
                                </Button>
                                <Button
                                    variant="outline"
                                    disabled={locked || !canBackup}
                                    title={canBackup ? undefined : t('Backups are not enabled for this plan.')}
                                    onClick={() => operate('backup')}
                                >
                                    {t('Back up now')}
                                </Button>
                                {!canBackup ? (
                                    <p className="text-xs text-zinc-500">
                                        {t('Backups are not enabled for this plan.')}
                                    </p>
                                ) : null}
                            </CardContent>
                        </Card>

                        <Card className="border-red-200">
                            <CardHeader>
                                <CardTitle>{t('Danger zone')}</CardTitle>
                                <CardDescription>
                                    {suspended
                                        ? t('Restore a backup from the list, resume, or delete the tenant.')
                                        : t('Suspend the tenant to restore a backup or delete it.')}
                                </CardDescription>
                            </CardHeader>
                            <CardContent className="flex flex-col gap-2">
                                {suspended ? (
                                    <>
                                        <Button variant="outline" disabled={busy} onClick={resume}>
                                            {t('Resume')}
                                        </Button>
                                        <Button variant="destructive" disabled={locked} onClick={destroy}>
                                            {t('Delete tenant')}
                                        </Button>
                                    </>
                                ) : (
                                    <Button
                                        variant="destructive"
                                        disabled={busy || tenant.status !== 'ready'}
                                        onClick={suspend}
                                    >
                                        {t('Suspend')}
                                    </Button>
                                )}
                            </CardContent>
                        </Card>
                    </div>
                )}
            </div>
        </Page>
    );
}
