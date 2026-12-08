import { Link, router } from '@inertiajs/react';
import { createColumnHelper, type RowSelectionState } from '@tanstack/react-table';
import { useEffect, useMemo, useState } from 'react';

import { BulkBar } from '@/components/bulk-bar';
import { Combobox } from '@/components/combobox';
import { useConfirm } from '@/components/confirm-dialog';
import { DataTable } from '@/components/data-table';
import { FilterField, filterSelectClass, ListFilters } from '@/components/list-filters';
import { Pagination } from '@/components/pagination';
import { TenantMigrationBadge } from '@/components/tenant-migration-badge';
import { TenantStatusBadge } from '@/components/tenant-status-badge';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Page } from '@/components/page';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { listEmptyMessage, useListQuery } from '@/lib/list-query';
import { planName, useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import type { Paginator, Plan, Tenant } from '@/types';

const migrationLabels: Record<string, string> = {
    current: 'Up to date',
    pending: 'Needs migration',
    migrating: 'Migrating',
    failed: 'Migration failed',
};

const column = createColumnHelper<Tenant>();

const endingLabels: Record<string, string> = {
    '7': 'Within 7 days',
    '30': 'Within 30 days',
    expired: 'Already ended',
};

/** The plan, with when it drops to free: its expiry or, without one, the end of its trial. */
function PlanCell({ tenant, plans }: { tenant: Tenant; plans: Plan[] }) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const plan = tenant.plan;
    const name = t(planName(plans, plan));
    const deadline = tenant.plan_expires_at ?? tenant.trial_ends_at;
    if (plan === 'free' || !deadline) return <>{name}</>;
    const ended = new Date(deadline).getTime() <= Date.now();
    const label = tenant.plan_expires_at
        ? t('Expires {date}', { date: formatDateTime(deadline) })
        : t('Trial ends {date}', { date: formatDateTime(deadline) });
    return (
        <div className="space-y-0.5">
            <div>{name}</div>
            <div className={ended ? 'text-xs text-red-600' : 'text-xs text-muted-foreground'}>
                {ended ? t('Ended {date}', { date: formatDateTime(deadline) }) : label}
            </div>
        </div>
    );
}

function canMigrate(tenant: Tenant) {
    return tenant.status === 'ready' || tenant.status === 'suspended';
}

export default function TenantsIndex({
    tenants,
    q = '',
    status = '',
    migration = '',
    plan = '',
    tag = '',
    ending = '',
    plans = [],
    all_tags: allTags,
}: {
    tenants: Paginator<Tenant>;
    q?: string;
    status?: string;
    migration?: string;
    plan?: string;
    tag?: string;
    ending?: string;
    plans?: Plan[];
    all_tags?: string[];
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const manage = useCan()('platform.tenants.manage');
    const [rowSelection, setRowSelection] = useState<RowSelectionState>({});
    const selectedIds = Object.keys(rowSelection)
        .filter((id) => rowSelection[id])
        .map(Number);
    const list = useListQuery(
        '/platform/tenants',
        { q, status, migration, plan, tag, ending },
        { onVisit: () => setRowSelection({}) },
    );
    const confirm = useConfirm();
    const { busy, confirmThen } = useVisitLock();

    // Tags load after the list, so a large tag set never slows the first paint.
    useEffect(() => {
        if (allTags === undefined) router.reload({ only: ['all_tags'] });
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    async function migrateAll() {
        await confirmThen(
            () =>
                confirm({
                    title: t('Migrate all tenants?'),
                    description: t('Queues a migration for every ready or suspended tenant. Busy tenants are skipped.'),
                    confirmLabel: t('Queue migrations'),
                }),
            (opts) => router.post('/platform/tenant-migrations', {}, opts),
        );
    }

    async function migrateBehind() {
        await confirmThen(
            () =>
                confirm({
                    title: t('Migrate behind tenants?'),
                    description: t(
                        'Queues a migration for tenants whose schema is behind or whose latest migrate failed. Busy tenants are skipped.',
                    ),
                    confirmLabel: t('Queue migrations'),
                }),
            (opts) => router.post('/platform/tenant-migrations', { behind_only: true }, opts),
        );
    }

    async function migrateSelected() {
        await confirmThen(
            () =>
                confirm({
                    title: t('Migrate {count} selected tenants?', { count: selectedIds.length }),
                    description: t('Busy tenants are skipped.'),
                    confirmLabel: t('Queue migrations'),
                }),
            (opts) => router.post('/platform/tenant-migrations', { ids: selectedIds }, opts),
            { onSuccess: () => setRowSelection({}) },
        );
    }

    const columns = useMemo(
        () => [
            column.accessor('code', {
                header: t('Code'),
                cell: (info) => <span className="font-mono text-xs">{info.getValue()}</span>,
            }),
            column.accessor('name', {
                header: t('Name'),
                cell: ({ row }) => (
                    <div className="space-y-1">
                        <Link
                            className="font-medium underline-offset-4 hover:underline"
                            href={`/platform/tenants/${row.original.id}`}
                        >
                            {row.original.name}
                        </Link>
                        {row.original.tags && row.original.tags.length > 0 ? (
                            <div className="flex flex-wrap gap-1">
                                {row.original.tags.map((item) => (
                                    <Badge key={item.id} variant="secondary" className="px-1.5 py-0 text-[11px]">
                                        {item.tag}
                                    </Badge>
                                ))}
                            </div>
                        ) : null}
                    </div>
                ),
            }),
            column.accessor('status', {
                header: t('Status'),
                cell: ({ getValue }) => <TenantStatusBadge status={getValue()} />,
            }),
            column.accessor('migration_status', {
                header: t('Schema'),
                cell: ({ getValue }) => <TenantMigrationBadge status={getValue()} />,
            }),
            column.accessor('plan', {
                header: t('Plan'),
                cell: ({ row }) => <PlanCell tenant={row.original} plans={plans} />,
            }),
            column.accessor((row) => row.domains?.map((d) => d.host).join(', ') || '-', {
                id: 'domains',
                header: t('Domains'),
            }),
            column.accessor('db_driver', { header: t('Database') }),
            column.accessor('created_at', {
                header: t('Created'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
        ],
        [t, formatDateTime, plans],
    );

    return (
        <Page
            title={t('Tenants')}
            actions={
                <div className="flex flex-wrap gap-2">
                    <Button asChild variant="outline">
                        <a href={`/platform/tenants/export?${new URLSearchParams(list.params).toString()}`}>
                            {t('Export CSV')}
                        </a>
                    </Button>
                    {manage && (
                        <>
                            <Button type="button" variant="outline" disabled={busy} onClick={migrateBehind}>
                                {t('Migrate behind tenants')}
                            </Button>
                            <Button type="button" variant="outline" disabled={busy} onClick={migrateAll}>
                                {t('Migrate all tenants')}
                            </Button>
                            <Button asChild>
                                <Link href="/platform/tenants/create">{t('New tenant')}</Link>
                            </Button>
                        </>
                    )}
                </div>
            }
        >
            <div className="space-y-4">
                <ListFilters
                    list={list}
                    search="q"
                    searchPlaceholder={t('Code, name or domain starts with…')}
                    fields={{
                        status: {
                            label: t('Status'),
                            display: (value) => t(value.charAt(0).toUpperCase() + value.slice(1)),
                        },
                        migration: {
                            label: t('Schema'),
                            display: (value) => t(migrationLabels[value] ?? value),
                        },
                        plan: { label: t('Plan'), display: (value) => t(planName(plans, value)) },
                        tag: { label: t('Tag') },
                        ending: {
                            label: t('Plan ends'),
                            display: (value) => t(endingLabels[value] ?? value),
                        },
                    }}
                >
                    <FilterField id="status" label={t('Status')}>
                        <select
                            id="status"
                            className={filterSelectClass}
                            value={list.values.status}
                            onChange={(e) => list.set({ status: e.target.value })}
                        >
                            <option value="">{t('All statuses')}</option>
                            <option value="pending">{t('Pending')}</option>
                            <option value="ready">{t('Ready')}</option>
                            <option value="suspended">{t('Suspended')}</option>
                        </select>
                    </FilterField>
                    <FilterField id="migration" label={t('Schema')}>
                        <select
                            id="migration"
                            className={filterSelectClass}
                            value={list.values.migration}
                            onChange={(e) => list.set({ migration: e.target.value })}
                        >
                            <option value="">{t('All schemas')}</option>
                            {Object.entries(migrationLabels).map(([value, label]) => (
                                <option key={value} value={value}>
                                    {t(label)}
                                </option>
                            ))}
                        </select>
                    </FilterField>
                    <FilterField id="plan" label={t('Plan')}>
                        <Combobox
                            id="plan"
                            className="w-full sm:w-40"
                            clearable
                            placeholder={t('All plans')}
                            options={plans.map((p) => ({ value: p.slug, label: t(p.name) }))}
                            value={list.values.plan}
                            onChange={(value) => list.set({ plan: value })}
                        />
                    </FilterField>
                    <FilterField id="tag" label={t('Tag')}>
                        <Combobox
                            id="tag"
                            className="w-full sm:w-40"
                            clearable
                            placeholder={t('All tags')}
                            options={(allTags ?? []).map((name) => ({
                                value: name,
                                label: name,
                            }))}
                            value={list.values.tag}
                            onChange={(value) => list.set({ tag: value })}
                        />
                    </FilterField>
                    <FilterField id="ending" label={t('Plan ends')}>
                        <select
                            id="ending"
                            className={filterSelectClass}
                            value={list.values.ending}
                            onChange={(e) => list.set({ ending: e.target.value })}
                        >
                            <option value="">{t('Any time')}</option>
                            {Object.entries(endingLabels).map(([value, label]) => (
                                <option key={value} value={value}>
                                    {t(label)}
                                </option>
                            ))}
                        </select>
                    </FilterField>
                </ListFilters>
                {manage && (
                    <BulkBar count={selectedIds.length} onClear={() => setRowSelection({})}>
                        <Button size="sm" variant="outline" disabled={busy} onClick={migrateSelected}>
                            {t('Migrate selected')}
                        </Button>
                    </BulkBar>
                )}
                <DataTable
                    columns={columns}
                    data={tenants.data}
                    getRowId={(row) => String(row.id)}
                    enableRowSelection={manage ? (row) => canMigrate(row.original) : undefined}
                    rowSelection={manage ? rowSelection : undefined}
                    onRowSelectionChange={manage ? setRowSelection : undefined}
                    loading={list.pending}
                    empty={listEmptyMessage(t, list, { empty: t('No tenants.') })}
                    emptyAction={
                        list.active.length === 0 && manage ? (
                            <Button asChild size="sm">
                                <Link href="/platform/tenants/create">{t('New tenant')}</Link>
                            </Button>
                        ) : undefined
                    }
                />
                <Pagination paginator={tenants} />
            </div>
        </Page>
    );
}
