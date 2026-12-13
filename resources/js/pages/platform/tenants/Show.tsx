import { Link, router, usePage, usePoll } from '@inertiajs/react';
import { ExternalLink } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { SecretValue } from '@/components/copy-button';
import {
    buildDatabaseURL,
    DatabaseURLFields,
    emptyDatabaseConnection,
    type DatabaseConnection,
    type DatabaseDefaults,
} from '@/components/database-url-fields';
import { ComboboxField, DateField, MultiComboboxField, TextField } from '@/components/form-fields';
import { TenantMigrationBadge } from '@/components/tenant-migration-badge';
import { OperationStatusBadge, operationKindLabels, RetryOperationButton } from '@/components/tenant-operation';
import { TenantStatusBadge } from '@/components/tenant-status-badge';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { ActivityHistory, type HistoryEntry, type HistoryLabels } from '@/components/activity-history';
import { Page } from '@/components/page';
import { useUnsavedChanges } from '@/lib/form-guards';
import { formatBytes, useFormatDateTime, useT } from '@/lib/i18n';
import { lastLocalDay, useTimezone } from '@/lib/timezone';
import { planName, useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import type {
    BackupPolicy,
    ImpersonationToken,
    Plan,
    Tenant,
    TenantBackup,
    TenantOperation,
    TenantOperationKind,
    TenantStorageSummary,
} from '@/types';

type InviteRow = {
    id: number;
    code: string;
    expires_at: string;
};

type Props = {
    tenant: Tenant;
    database_url: string;
    database_defaults?: DatabaseDefaults | null;
    storage: TenantStorageSummary;
    operations: TenantOperation[];
    pending_migrations?: string[];
    invites?: InviteRow[];
    backups: TenantBackup[];
    backup_policy: BackupPolicy;
    plans: Plan[];
    impersonation?: ImpersonationToken | null;
    tenant_users?: string[];
    all_tags?: string[];
    stripe_url?: string;
    /** Deferred: undefined while loading; empty without logs.view. */
    history?: HistoryEntry[];
};

export default function TenantShow({
    tenant,
    database_url,
    database_defaults,
    storage,
    operations,
    pending_migrations: pendingMigrations,
    invites = [],
    backups,
    backup_policy,
    plans,
    impersonation,
    tenant_users,
    all_tags: allTags,
    stripe_url: stripeURL,
    history,
}: Props) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const timezone = useTimezone();
    const confirm = useConfirm();
    const can = useCan();
    const manage = can('platform.tenants.manage');
    const { busy, visit, run, confirmThen } = useVisitLock();
    const [plan, setPlan] = useState(tenant.plan);
    const savedTrial = lastLocalDay(timezone, tenant.trial_ends_at);
    const savedExpiry = lastLocalDay(timezone, tenant.plan_expires_at);
    const [trialEnds, setTrialEnds] = useState(savedTrial);
    const [planExpires, setPlanExpires] = useState(savedExpiry);
    const [database, setDatabase] = useState<DatabaseConnection>(emptyDatabaseConnection);
    const [databaseError, setDatabaseError] = useState('');
    const databaseURL = buildDatabaseURL(database);
    const [storageEndpoint, setStorageEndpoint] = useState('');
    const [storageRegion, setStorageRegion] = useState('');
    const [storageBucket, setStorageBucket] = useState('');
    const [storageAccessKey, setStorageAccessKey] = useState('');
    const [storageSecretKey, setStorageSecretKey] = useState('');
    const [storageURL, setStorageURL] = useState('');
    const [storagePathStyle, setStoragePathStyle] = useState(true);
    const [storageError, setStorageError] = useState('');
    const [impersonateEmail, setImpersonateEmail] = useState('');
    // Flash lasts one response; keep the link after the page polls.
    const flashedInvite = usePage().flash.invite_link;
    const [inviteLink, setInviteLink] = useState(flashedInvite ?? '');
    useEffect(() => {
        if (flashedInvite) setInviteLink(flashedInvite);
    }, [flashedInvite]);
    const path = `/platform/tenants/${tenant.id}`;
    const active = operations.some((op) => op.status === 'queued' || op.status === 'running');
    const suspended = tenant.status === 'suspended';
    const locked = busy || active;
    const canImpersonate = tenant.status === 'ready';

    useEffect(() => {
        setPlan(tenant.plan);
        setTrialEnds(savedTrial);
        setPlanExpires(savedExpiry);
    }, [tenant.plan, savedTrial, savedExpiry]);
    const planChanged = plan !== tenant.plan || trialEnds !== savedTrial || planExpires !== savedExpiry;

    // Operations run on a queue worker; refresh while one is unfinished.
    const poll = usePoll(
        3000,
        {
            only: [
                'tenant',
                'operations',
                'pending_migrations',
                'invites',
                'backups',
                'database_url',
                'storage',
                'impersonation',
                'plans',
            ],
        },
        { autoStart: false },
    );
    useEffect(() => {
        if (active) poll.start();
        else poll.stop();
        return poll.stop;
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [active]);

    const operate = (kind: TenantOperationKind, backup = '', opts = visit()) =>
        router.post(`${path}/operations`, { kind, backup }, opts);

    // The user list opens the tenant's database, so it loads only when the picker can be used.
    const pickUsers = manage && canImpersonate;
    useEffect(() => {
        if (pickUsers && tenant_users === undefined) router.reload({ only: ['tenant_users'] });
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [pickUsers]);
    useEffect(() => {
        if (manage && allTags === undefined) router.reload({ only: ['all_tags'] });
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [manage]);
    useEffect(() => {
        if (pendingMigrations === undefined) router.reload({ only: ['pending_migrations'] });
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    async function migrate() {
        await confirmThen(
            () =>
                confirm({
                    title: t('Run migrations for "{name}"?', { name: tenant.name }),
                    description: t(
                        'Pending schema changes are applied to its database. Take a backup first if unsure.',
                    ),
                    confirmLabel: t('Run migrations'),
                }),
            (opts) => operate('migrate', '', opts),
        );
    }

    async function resume() {
        await confirmThen(
            () =>
                confirm({
                    title: t('Resume "{name}"?', { name: tenant.name }),
                    description: t('Its users can sign in again and queued jobs continue.'),
                    confirmLabel: t('Resume'),
                }),
            (opts) => router.delete(`${path}/suspension`, opts),
        );
    }

    async function revokeInvite(invite: InviteRow) {
        await confirmThen(
            () =>
                confirm({
                    title: t('Revoke invite {code}?', { code: invite.code }),
                    description: t('The invite link stops working immediately.'),
                    confirmLabel: t('Revoke'),
                    destructive: true,
                }),
            (opts) => router.delete(`${path}/invites/${invite.id}`, opts),
        );
    }

    async function suspend() {
        await confirmThen(
            () =>
                confirm({
                    title: t('Suspend "{name}"?', { name: tenant.name }),
                    description: t('Its users lose access until you resume it. Queued jobs wait.'),
                    confirmLabel: t('Suspend'),
                    destructive: true,
                }),
            (opts) => router.post(`${path}/suspension`, {}, opts),
        );
    }

    async function restore(backup: TenantBackup) {
        await confirmThen(
            () =>
                confirm({
                    title: t('Restore {backup}?', { backup: backup.name }),
                    description: t("All of {name}'s current data is replaced by this backup.", { name: tenant.name }),
                    confirmLabel: t('Restore'),
                    destructive: true,
                }),
            (opts) => operate('restore', backup.name, opts),
        );
    }

    async function destroy() {
        await confirmThen(
            () =>
                confirm({
                    title: t('Delete "{name}"?', { name: tenant.name }),
                    description: t('The tenant, its domains and its database are removed. A final backup is kept.'),
                    confirmLabel: t('Delete tenant'),
                    destructive: true,
                    requireText: tenant.code,
                }),
            (opts) => operate('delete', '', opts),
        );
    }

    const savedDomains = (tenant.domains ?? []).map((d) => d.host).join('\n');
    const savedTags = (tenant.tags ?? []).map((tag) => tag.tag);
    const [editName, setEditName] = useState(tenant.name);
    const [editDomains, setEditDomains] = useState(savedDomains);
    const [editNotes, setEditNotes] = useState(tenant.notes ?? '');
    const [editTags, setEditTags] = useState(savedTags);
    const profileChanged =
        editName !== tenant.name ||
        editDomains.trim() !== savedDomains ||
        editNotes.trim() !== (tenant.notes ?? '') ||
        editTags.join('\n') !== savedTags.join('\n');
    const storageDirty =
        storageEndpoint !== '' ||
        storageRegion !== '' ||
        storageBucket !== '' ||
        storageAccessKey !== '' ||
        storageSecretKey !== '' ||
        storageURL !== '';
    useUnsavedChanges(profileChanged || planChanged || databaseURL !== '' || storageDirty);

    useEffect(() => {
        setEditName(tenant.name);
        setEditDomains((tenant.domains ?? []).map((d) => d.host).join('\n'));
        setEditNotes(tenant.notes ?? '');
        setEditTags((tenant.tags ?? []).map((tag) => tag.tag));
    }, [tenant.name, tenant.domains, tenant.notes, tenant.tags]);

    const details: [string, ReactNode][] = [
        [t('Code'), <span className="font-mono">{tenant.code}</span>],
        [t('Status'), <TenantStatusBadge status={tenant.status} />],
        [t('Schema'), <TenantMigrationBadge status={tenant.migration_status} />],
        [t('Plan'), t(planName(plans, tenant.plan))],
        ...(stripeURL
            ? [
                  [
                      t('Stripe customer'),
                      <a
                          href={stripeURL}
                          target="_blank"
                          rel="noreferrer"
                          className="inline-flex items-center gap-1 font-mono text-xs underline-offset-4 hover:underline"
                      >
                          {tenant.stripe_customer_id}
                          <ExternalLink aria-hidden className="h-3 w-3" />
                      </a>,
                  ] as [string, ReactNode],
              ]
            : []),
        ...(tenant.trial_ends_at ? [[t('Trial ends'), savedTrial] as [string, ReactNode]] : []),
        ...(tenant.plan_expires_at ? [[t('Plan expires'), savedExpiry] as [string, ReactNode]] : []),
        ...(savedTags.length > 0
            ? [
                  [
                      t('Tags'),
                      <span className="flex flex-wrap gap-1">
                          {savedTags.map((tag) => (
                              <Badge key={tag} variant="secondary">
                                  {tag}
                              </Badge>
                          ))}
                      </span>,
                  ] as [string, ReactNode],
              ]
            : []),
        ...((tenant.domains ?? []).length > 0
            ? [
                  [
                      t('Custom domains'),
                      <div className="space-y-1.5">
                          {(tenant.domains ?? []).map((d) => (
                              <div key={d.id} className="flex flex-wrap items-center gap-2">
                                  <span className="font-mono text-xs">{d.host}</span>
                                  {d.is_primary && <Badge variant="secondary">{t('Primary')}</Badge>}
                                  <Badge variant={d.status === 'verified' ? 'default' : 'outline'}>
                                      {d.status === 'verified' ? t('Verified') : t('Pending')}
                                  </Badge>
                                  {d.status !== 'verified' && manage && (
                                      <Button
                                          size="sm"
                                          variant="outline"
                                          className="h-6 px-2 text-xs"
                                          onClick={() =>
                                              router.post(
                                                  `/platform/tenants/${tenant.id}/domains/${d.id}/verify`,
                                                  {},
                                                  { preserveScroll: true },
                                              )
                                          }
                                      >
                                          {t('Verify DNS')}
                                      </Button>
                                  )}
                              </div>
                          ))}
                      </div>,
                  ] as [string, ReactNode],
              ]
            : []),
        ...(tenant.notes
            ? [[t('Notes'), <span className="whitespace-pre-wrap">{tenant.notes}</span>] as [string, ReactNode]]
            : []),
        [t('Database'), <span className="font-mono text-xs">{database_url}</span>],
        [
            t('File storage'),
            storage.configured ? (
                <span className="font-mono text-xs">
                    {storage.bucket}
                    {storage.endpoint ? ` @ ${storage.endpoint}` : ''}
                </span>
            ) : (
                t('Shared platform disks')
            ),
        ],
        [t('Last migrated'), formatDateTime(tenant.migrated_at)],
        ...(pendingMigrations && pendingMigrations.length > 0
            ? [
                  [
                      t('Pending migrations'),
                      <ul className="space-y-1 font-mono text-xs">
                          {pendingMigrations.map((name) => (
                              <li key={name}>{name}</li>
                          ))}
                      </ul>,
                  ] as [string, ReactNode],
              ]
            : tenant.migration_status === 'current'
              ? [[t('Pending migrations'), t('Migrations are up to date.')] as [string, ReactNode]]
              : []),
        [t('Created'), formatDateTime(tenant.created_at)],
    ];

    function saveProfile() {
        run((opts) =>
            router.put(
                path,
                {
                    name: editName.trim(),
                    domains: editDomains
                        .split('\n')
                        .map((line) => line.trim().toLowerCase())
                        .filter(Boolean),
                    notes: editNotes.trim(),
                    tags: editTags,
                },
                opts,
            ),
        );
    }

    const policy = [
        t('Stored on the {disk} disk', { disk: backup_policy.disk }),
        backup_policy.keep > 0 ? t('keeping the newest {count}', { count: backup_policy.keep }) : t('keeping all'),
        backup_policy.daily ? t('backed up daily') : t('no daily backup'),
        backup_policy.encrypt ? t('encrypted at rest') : t('not app-encrypted'),
    ].join(t(', '));

    async function savePlan() {
        await confirmThen(
            () =>
                confirm({
                    title: t('Save the plan of "{name}" as {plan}?', {
                        name: tenant.name,
                        plan: t(planName(plans, plan)),
                    }),
                    description: t('Features not included in the new plan are turned off right away.'),
                    confirmLabel: t('Save plan'),
                }),
            (opts) =>
                router.put(
                    `${path}/plan`,
                    {
                        plan,
                        trial_ends_at: trialEnds,
                        plan_expires_at: planExpires,
                        tz: timezone,
                    },
                    opts,
                ),
        );
    }

    async function changeDatabase() {
        await confirmThen(
            () =>
                confirm({
                    title: t('Point "{name}" at another database?', {
                        name: tenant.name,
                    }),
                    description: t(
                        'The tenant serves from the new database once resumed. Its current database is left as it is.',
                    ),
                    confirmLabel: t('Change database'),
                    destructive: true,
                    requireText: tenant.code,
                }),
            (opts) => router.put(`${path}/database`, { database_url: databaseURL }, opts),
            {
                onSuccess: () => {
                    setDatabase(emptyDatabaseConnection());
                    setDatabaseError('');
                },
                onError: (errors) => setDatabaseError(errors.database_url ?? ''),
            },
        );
    }

    function storagePayload() {
        return {
            endpoint: storageEndpoint.trim(),
            region: storageRegion.trim(),
            bucket: storageBucket.trim(),
            access_key: storageAccessKey.trim(),
            secret_key: storageSecretKey.trim(),
            url: storageURL.trim(),
            path_style: storagePathStyle,
        };
    }

    function clearStorageForm() {
        setStorageEndpoint('');
        setStorageRegion('');
        setStorageBucket('');
        setStorageAccessKey('');
        setStorageSecretKey('');
        setStorageURL('');
        setStoragePathStyle(true);
        setStorageError('');
    }

    async function saveStorage() {
        await confirmThen(
            () =>
                confirm({
                    title: t('Save storage for "{name}"?', { name: tenant.name }),
                    description: t(
                        'Existing files stay on the shared disks until you run migrate storage. New uploads use this bucket once resumed.',
                    ),
                    confirmLabel: t('Save storage'),
                    destructive: true,
                    requireText: tenant.code,
                }),
            (opts) => router.put(`${path}/storage`, storagePayload(), opts),
            {
                onSuccess: () => clearStorageForm(),
                onError: (errors) => setStorageError(errors.bucket ?? errors.endpoint ?? ''),
            },
        );
    }

    async function clearStorage() {
        await confirmThen(
            () =>
                confirm({
                    title: t('Clear storage for "{name}"?', { name: tenant.name }),
                    description: t(
                        'The tenant uses shared platform disks again. Objects in the tenant bucket are left as they are.',
                    ),
                    confirmLabel: t('Clear storage'),
                    destructive: true,
                    requireText: tenant.code,
                }),
            (opts) => router.delete(`${path}/storage`, opts),
        );
    }

    function probeStorage() {
        run((opts) => router.post(`${path}/storage/probe`, storagePayload(), opts));
    }

    async function migrateStorage() {
        await confirmThen(
            () =>
                confirm({
                    title: t('Copy shared-disk files for "{name}" onto its bucket?', {
                        name: tenant.name,
                    }),
                    description: t(
                        'Objects under tenants/{id}/ on the shared disks are copied onto the tenant bucket. Shared copies are left in place.',
                    ),
                    confirmLabel: t('Migrate storage'),
                    requireText: tenant.code,
                }),
            (opts) => operate('migrate_storage', '', opts),
        );
    }

    async function issueImpersonation(mode: 'token' | 'session' = 'token') {
        await confirmThen(
            () =>
                confirm({
                    title: t('Sign in as {email}?', { email: impersonateEmail }),
                    description: t('You act with this user\'s permissions in "{name}". The access is logged.', {
                        name: tenant.name,
                    }),
                    confirmLabel: mode === 'session' ? t('Open session link') : t('Issue token'),
                    destructive: true,
                }),
            (opts) => router.post(`${path}/impersonation`, { email: impersonateEmail, mode }, opts),
        );
    }

    function createInvite() {
        run((opts) => router.post(`${path}/invites`, {}, opts));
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
            <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_22rem] xl:items-start">
                <div className="min-w-0 space-y-6">
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Tenant details')}</CardTitle>
                        </CardHeader>
                        <CardContent className="space-y-4">
                            <dl className="space-y-3 text-sm">
                                {details.map(([label, value]) => (
                                    <div key={label} className="grid gap-1 sm:grid-cols-[9rem_1fr]">
                                        <dt className="font-medium text-zinc-500 dark:text-zinc-400">{label}</dt>
                                        <dd className="break-all">{value}</dd>
                                    </div>
                                ))}
                            </dl>
                            {manage ? (
                                <div className="space-y-3 border-t border-zinc-100 dark:border-zinc-800 pt-4">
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
                                            className="min-h-24 w-full rounded-md border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900 px-3 py-2 font-mono text-sm"
                                            value={editDomains}
                                            disabled={busy}
                                            onChange={(e) => setEditDomains(e.target.value)}
                                            placeholder={t('Custom domains (optional, one per line)')}
                                        />
                                    </div>
                                    <MultiComboboxField
                                        id="tenant-tags"
                                        label={t('Tags')}
                                        creatable
                                        disabled={busy}
                                        placeholder={t('Such as vip or migrating')}
                                        options={[...new Set([...(allTags ?? []), ...editTags])].map((tag) => ({
                                            value: tag,
                                            label: tag,
                                        }))}
                                        value={editTags}
                                        onChange={setEditTags}
                                    />
                                    <div className="space-y-1">
                                        <Label htmlFor="tenant-notes">{t('Internal notes')}</Label>
                                        <textarea
                                            id="tenant-notes"
                                            className="min-h-24 w-full rounded-md border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900 px-3 py-2 text-sm"
                                            value={editNotes}
                                            disabled={busy}
                                            maxLength={5000}
                                            onChange={(e) => setEditNotes(e.target.value)}
                                            placeholder={t('Only platform operators see these notes.')}
                                        />
                                    </div>
                                    <Button
                                        size="sm"
                                        disabled={busy || !editName.trim() || !profileChanged}
                                        onClick={saveProfile}
                                    >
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
                                <p className="text-sm text-zinc-500 dark:text-zinc-400">{t('No backups yet.')}</p>
                            ) : (
                                <div className="overflow-x-auto overscroll-x-contain">
                                    <Table containerClassName="overflow-visible">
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
                                                            <div className="flex justify-end gap-2">
                                                                <Button asChild size="sm" variant="outline">
                                                                    <a
                                                                        href={`${path}/backups/${encodeURIComponent(backup.name)}/download`}
                                                                    >
                                                                        {t('Download')}
                                                                    </a>
                                                                </Button>
                                                                <Button
                                                                    size="sm"
                                                                    variant="outline"
                                                                    disabled={locked || !suspended}
                                                                    title={
                                                                        suspended
                                                                            ? undefined
                                                                            : t('Suspend the tenant first.')
                                                                    }
                                                                    onClick={() => restore(backup)}
                                                                >
                                                                    {t('Restore')}
                                                                </Button>
                                                            </div>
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
                                <p className="text-sm text-zinc-500 dark:text-zinc-400">{t('No operations yet.')}</p>
                            ) : (
                                <div className="overflow-x-auto overscroll-x-contain">
                                    <Table containerClassName="overflow-visible">
                                        <TableHeader>
                                            <TableRow>
                                                <TableHead>{t('Operation')}</TableHead>
                                                <TableHead>{t('Status')}</TableHead>
                                                <TableHead>{t('By')}</TableHead>
                                                <TableHead>{t('Queued')}</TableHead>
                                                <TableHead>{t('Finished')}</TableHead>
                                                <TableHead>{t('Result')}</TableHead>
                                                {manage && <TableHead />}
                                            </TableRow>
                                        </TableHeader>
                                        <TableBody>
                                            {operations.map((op) => (
                                                <TableRow key={op.id}>
                                                    <TableCell>{t(operationKindLabels[op.kind])}</TableCell>
                                                    <TableCell>
                                                        <OperationStatusBadge status={op.status} />
                                                    </TableCell>
                                                    <TableCell>{op.operator_name || t('System')}</TableCell>
                                                    <TableCell>{formatDateTime(op.created_at)}</TableCell>
                                                    <TableCell>{formatDateTime(op.finished_at)}</TableCell>
                                                    <TableCell className="max-w-md text-xs break-words">
                                                        {op.message || '-'}
                                                    </TableCell>
                                                    {manage && (
                                                        <TableCell className="text-right">
                                                            {!locked && <RetryOperationButton operation={op} />}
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
                    {can('logs.view') ? <ActivityHistory entries={history} labels={tenantHistoryLabels} /> : null}
                </div>

                {manage && (
                    <div className="min-w-0 space-y-6">
                        <Card>
                            <CardHeader>
                                <CardTitle>{t('Payment products')}</CardTitle>
                            </CardHeader>
                            <CardContent>
                                <Button asChild variant="outline">
                                    <Link href={`/platform/payments/tenants/${tenant.id}/products`}>
                                        {t('Grant payment products')}
                                    </Link>
                                </Button>
                            </CardContent>
                        </Card>

                        <Card>
                            <CardHeader>
                                <CardTitle>{t('Wallet')}</CardTitle>
                            </CardHeader>
                            <CardContent>
                                <Button asChild variant="outline">
                                    <Link href={`/platform/tenants/${tenant.id}/wallet`}>{t('Adjust wallet')}</Link>
                                </Button>
                            </CardContent>
                        </Card>

                        <Card>
                            <CardHeader>
                                <CardTitle>{t('Plan')}</CardTitle>
                            </CardHeader>
                            <CardContent className="space-y-3">
                                <ComboboxField
                                    id="plan"
                                    label={t('Plan')}
                                    options={plans.map((p) => ({
                                        value: p.slug,
                                        label: t(p.name),
                                    }))}
                                    value={plan}
                                    onChange={setPlan}
                                />
                                <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-1">
                                    <DateField
                                        id="trial-ends"
                                        label={t('Trial ends')}
                                        value={trialEnds}
                                        disabled={busy}
                                        onChange={setTrialEnds}
                                    />
                                    <DateField
                                        id="plan-expires"
                                        label={t('Plan expires')}
                                        value={planExpires}
                                        disabled={busy}
                                        onChange={setPlanExpires}
                                    />
                                </div>
                                <p className="text-xs text-zinc-500 dark:text-zinc-400">
                                    {t('The plan drops to free after the last day. Leave a date empty for no limit.')}
                                </p>
                                <Button disabled={busy || !planChanged} onClick={savePlan}>
                                    {t('Save plan')}
                                </Button>
                            </CardContent>
                        </Card>

                        <Card>
                            <CardHeader>
                                <CardTitle>{t('Impersonation')}</CardTitle>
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
                                        <p className="text-zinc-600 dark:text-zinc-400">
                                            {impersonation.email} @ {impersonation.host_hint}
                                        </p>
                                    </div>
                                ) : null}
                                {tenant_users && tenant_users.length > 0 ? (
                                    <ComboboxField
                                        id="impersonate-email"
                                        label={t('Email')}
                                        placeholder={t('Choose a user')}
                                        disabled={!canImpersonate}
                                        options={tenant_users.map((email) => ({
                                            value: email,
                                            label: email,
                                        }))}
                                        value={impersonateEmail}
                                        onChange={setImpersonateEmail}
                                    />
                                ) : (
                                    <TextField
                                        id="impersonate-email"
                                        label={t('Email')}
                                        type="email"
                                        disabled={!canImpersonate}
                                        value={impersonateEmail}
                                        onChange={(e) => setImpersonateEmail(e.target.value)}
                                        placeholder="owner@acme.test"
                                    />
                                )}
                                {!canImpersonate ? (
                                    <p className="text-sm text-zinc-500 dark:text-zinc-400">
                                        {t('Tenant must be ready for impersonation.')}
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
                                        <p className="text-xs font-medium text-zinc-500 dark:text-zinc-400">
                                            {t('Open invites')}
                                        </p>
                                        <ul className="space-y-2">
                                            {invites.map((invite) => (
                                                <li
                                                    key={invite.id}
                                                    className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-zinc-200 dark:border-zinc-800 px-3 py-2 text-sm"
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
                                    <p className="mt-3 text-xs text-zinc-500 dark:text-zinc-400">
                                        {t('No open invites.')}
                                    </p>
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
                                    disabled={busy}
                                    onClick={() => run((opts) => router.post(`${path}/probe`, {}, opts))}
                                >
                                    {t('Check database connection')}
                                </Button>
                                <Button
                                    variant="outline"
                                    disabled={locked}
                                    onClick={() => run((opts) => operate('backup', '', opts))}
                                >
                                    {t('Back up now')}
                                </Button>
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
                                        <div className="mt-2 space-y-2 border-t border-zinc-100 dark:border-zinc-800 pt-3">
                                            <Label>{t('Move to another database')}</Label>
                                            <p className="text-xs text-zinc-500 dark:text-zinc-400">
                                                {t(
                                                    "For a failover or a moved database: it must already hold this tenant's schema.",
                                                )}
                                            </p>
                                            <DatabaseURLFields
                                                idPrefix="move-database"
                                                value={database}
                                                onChange={setDatabase}
                                                defaults={database_defaults}
                                                allowDefault={false}
                                                disabled={locked}
                                                databasePlaceholder={tenant.code ? `tenant_${tenant.code}` : undefined}
                                                error={databaseError}
                                            />
                                            <Button
                                                variant="outline"
                                                disabled={locked || !databaseURL}
                                                onClick={changeDatabase}
                                            >
                                                {t('Change database')}
                                            </Button>
                                        </div>
                                        <form
                                            className="mt-2 space-y-2 border-t border-zinc-100 dark:border-zinc-800 pt-3"
                                            autoComplete="off"
                                            onSubmit={(e) => e.preventDefault()}
                                        >
                                            <Label>{t('Tenant file storage')}</Label>
                                            <p className="text-xs text-zinc-500 dark:text-zinc-400">
                                                {storage.configured
                                                    ? t('S3-compatible bucket for this tenant (MinIO, R2, AWS).')
                                                    : t('Uses shared platform disks until a bucket is saved.')}
                                            </p>
                                            <Input
                                                className="font-mono text-xs"
                                                placeholder={t('Endpoint (MinIO / R2)')}
                                                name="tenant-storage-endpoint"
                                                autoComplete="off"
                                                value={storageEndpoint}
                                                disabled={locked}
                                                onChange={(e) => setStorageEndpoint(e.target.value)}
                                            />
                                            <Input
                                                className="font-mono text-xs"
                                                placeholder={t('Region')}
                                                name="tenant-storage-region"
                                                autoComplete="off"
                                                value={storageRegion}
                                                disabled={locked}
                                                onChange={(e) => setStorageRegion(e.target.value)}
                                            />
                                            <Input
                                                className="font-mono text-xs"
                                                placeholder={t('Bucket')}
                                                name="tenant-storage-bucket"
                                                autoComplete="off"
                                                value={storageBucket}
                                                disabled={locked}
                                                aria-invalid={storageError ? true : undefined}
                                                onChange={(e) => setStorageBucket(e.target.value)}
                                            />
                                            <Input
                                                className="font-mono text-xs"
                                                placeholder={t('Access key')}
                                                name="tenant-storage-access-key"
                                                autoComplete="off"
                                                data-1p-ignore
                                                data-lpignore="true"
                                                value={storageAccessKey}
                                                disabled={locked}
                                                onChange={(e) => setStorageAccessKey(e.target.value)}
                                            />
                                            <Input
                                                type="password"
                                                className="font-mono text-xs"
                                                placeholder={t('Secret key')}
                                                name="tenant-storage-secret-key"
                                                autoComplete="new-password"
                                                data-1p-ignore
                                                data-lpignore="true"
                                                value={storageSecretKey}
                                                disabled={locked}
                                                onChange={(e) => setStorageSecretKey(e.target.value)}
                                            />
                                            <Input
                                                className="font-mono text-xs"
                                                placeholder={t('Public URL (optional)')}
                                                name="tenant-storage-url"
                                                autoComplete="off"
                                                value={storageURL}
                                                disabled={locked}
                                                onChange={(e) => setStorageURL(e.target.value)}
                                            />
                                            <label className="flex items-center gap-2 text-xs text-zinc-600 dark:text-zinc-300">
                                                <input
                                                    type="checkbox"
                                                    checked={storagePathStyle}
                                                    disabled={locked}
                                                    onChange={(e) => setStoragePathStyle(e.target.checked)}
                                                />
                                                {t('Path-style endpoint (MinIO)')}
                                            </label>
                                            {storageError ? (
                                                <p className="text-xs text-red-600">{t(storageError)}</p>
                                            ) : null}
                                            <div className="flex flex-wrap gap-2">
                                                <Button
                                                    type="button"
                                                    variant="outline"
                                                    disabled={
                                                        locked ||
                                                        !storageBucket.trim() ||
                                                        !storageAccessKey.trim() ||
                                                        !storageSecretKey.trim()
                                                    }
                                                    onClick={probeStorage}
                                                >
                                                    {t('Probe storage')}
                                                </Button>
                                                <Button
                                                    type="button"
                                                    variant="outline"
                                                    disabled={
                                                        locked ||
                                                        !storageBucket.trim() ||
                                                        !storageAccessKey.trim() ||
                                                        !storageSecretKey.trim()
                                                    }
                                                    onClick={saveStorage}
                                                >
                                                    {t('Save storage')}
                                                </Button>
                                                {storage.configured ? (
                                                    <>
                                                        <Button
                                                            type="button"
                                                            variant="outline"
                                                            disabled={locked}
                                                            onClick={migrateStorage}
                                                        >
                                                            {t('Migrate storage')}
                                                        </Button>
                                                        <Button
                                                            type="button"
                                                            variant="destructive"
                                                            disabled={locked}
                                                            onClick={clearStorage}
                                                        >
                                                            {t('Clear storage')}
                                                        </Button>
                                                    </>
                                                ) : null}
                                            </div>
                                        </form>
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

const tenantHistoryLabels: HistoryLabels = {
    'PUT ': 'Edited',
    'PUT /plan': 'Changed plan',
    'POST /suspension': 'Suspended the tenant',
    'DELETE /suspension': 'Resumed the tenant',
    'POST /operations': 'Queued an operation',
    'PUT /database': 'Moved database',
    'PUT /storage': 'Changed file storage',
    'DELETE /storage': 'Reset file storage',
    'POST /impersonation': 'Signed in as a tenant user',
    'POST /invites': 'Created an invite',
    'DELETE /invites/{id}': 'Revoked an invite',
    'POST /domains/{id}/verify': 'Verified a domain',
    'POST /wallet/adjustments': 'Adjusted wallet balance',
    // Connection checks change nothing.
    'POST /probe': null,
    'POST /storage/probe': null,
};
