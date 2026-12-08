import { Link, router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { DataTable } from '@/components/data-table';
import { FilterField, filterSelectClass, ListFilters } from '@/components/list-filters';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { OperationStatusBadge, operationKindLabels, RetryOperationButton } from '@/components/tenant-operation';
import { Button } from '@/components/ui/button';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { listEmptyMessage, useListQuery } from '@/lib/list-query';
import { useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import type { CursorPaginator, TenantOperation } from '@/types';

const column = createColumnHelper<TenantOperation>();

const statusLabels: Record<TenantOperation['status'], string> = {
    queued: 'Queued',
    running: 'Running',
    succeeded: 'Succeeded',
    failed: 'Failed',
};

export default function OperationsIndex({
    operations,
    q = '',
    kind = '',
    status = '',
}: {
    operations: CursorPaginator<TenantOperation>;
    q?: string;
    kind?: string;
    status?: string;
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const manage = useCan()('platform.tenants.manage');
    const list = useListQuery('/platform/operations', { q, kind, status });
    const confirm = useConfirm();
    const { busy, confirmThen } = useVisitLock();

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

    const columns = useMemo(
        () => [
            column.accessor('tenant_code', {
                header: t('Tenant'),
                cell: ({ row }) => (
                    <Link
                        className="font-mono text-xs underline-offset-4 hover:underline"
                        href={`/platform/tenants/${row.original.tenant_id}`}
                    >
                        {row.original.tenant_code}
                    </Link>
                ),
            }),
            column.accessor('kind', {
                header: t('Operation'),
                cell: (info) => t(operationKindLabels[info.getValue()]),
            }),
            column.accessor('status', {
                header: t('Status'),
                cell: (info) => <OperationStatusBadge status={info.getValue()} />,
            }),
            column.accessor('operator_name', {
                header: t('By'),
                cell: (info) => info.getValue() || t('System'),
            }),
            column.accessor('created_at', {
                header: t('Queued'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            column.accessor('finished_at', {
                header: t('Finished'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            column.accessor('message', {
                header: t('Result'),
                cell: (info) => <span className="block max-w-md text-xs break-words">{info.getValue() || '-'}</span>,
            }),
            ...(manage
                ? [
                      column.display({
                          id: 'actions',
                          header: t('Actions'),
                          cell: ({ row }) => <RetryOperationButton operation={row.original} />,
                      }),
                  ]
                : []),
        ],
        [t, formatDateTime, manage],
    );

    return (
        <Page
            title={t('Operations')}
            actions={
                manage ? (
                    <div className="flex flex-wrap gap-2">
                        <Button type="button" variant="outline" disabled={busy} onClick={migrateBehind}>
                            {t('Migrate behind tenants')}
                        </Button>
                        <Button type="button" variant="outline" disabled={busy} onClick={migrateAll}>
                            {t('Migrate all tenants')}
                        </Button>
                    </div>
                ) : undefined
            }
        >
            <div className="space-y-4">
                <ListFilters
                    list={list}
                    search="q"
                    searchPlaceholder={t('Tenant code starts with…')}
                    fields={{
                        kind: {
                            label: t('Operation'),
                            display: (value) => t(operationKindLabels[value as TenantOperation['kind']] ?? value),
                        },
                        status: {
                            label: t('Status'),
                            display: (value) => t(statusLabels[value as TenantOperation['status']] ?? value),
                        },
                    }}
                >
                    <FilterField id="kind" label={t('Operation')}>
                        <select
                            id="kind"
                            className={filterSelectClass}
                            value={list.values.kind}
                            onChange={(e) => list.set({ kind: e.target.value })}
                        >
                            <option value="">{t('All operations')}</option>
                            {Object.entries(operationKindLabels).map(([value, label]) => (
                                <option key={value} value={value}>
                                    {t(label)}
                                </option>
                            ))}
                        </select>
                    </FilterField>
                    <FilterField id="status" label={t('Status')}>
                        <select
                            id="status"
                            className={filterSelectClass}
                            value={list.values.status}
                            onChange={(e) => list.set({ status: e.target.value })}
                        >
                            <option value="">{t('All statuses')}</option>
                            {Object.entries(statusLabels).map(([value, label]) => (
                                <option key={value} value={value}>
                                    {t(label)}
                                </option>
                            ))}
                        </select>
                    </FilterField>
                </ListFilters>
                <DataTable
                    columns={columns}
                    data={operations.data}
                    empty={listEmptyMessage(t, list, { empty: t('No operations yet.') })}
                />
                <Pagination paginator={operations} />
            </div>
        </Page>
    );
}
