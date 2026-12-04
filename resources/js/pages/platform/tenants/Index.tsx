import { Link } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { Combobox } from '@/components/combobox';
import { DataTable } from '@/components/data-table';
import { FilterField, filterSelectClass, ListFilters } from '@/components/list-filters';
import { Pagination } from '@/components/pagination';
import { TenantStatusBadge } from '@/components/tenant-status-badge';
import { Button } from '@/components/ui/button';
import { Page } from '@/components/page';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useListQuery } from '@/lib/list-query';
import { useCan } from '@/lib/utils';
import type { Paginator, Tenant } from '@/types';

const column = createColumnHelper<Tenant>();

export default function TenantsIndex({
    tenants,
    q = '',
    status = '',
    plan = '',
    plans = [],
    sort = 'id',
    dir = 'desc',
}: {
    tenants: Paginator<Tenant>;
    q?: string;
    status?: string;
    plan?: string;
    plans?: string[];
    sort?: string;
    dir?: string;
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const manage = useCan()('platform.tenants.manage');
    const list = useListQuery(
        '/platform/tenants',
        { q, status, plan, sort, dir },
        { sortable: ['id', 'code', 'name', 'status', 'plan', 'created_at'] },
    );

    const columns = useMemo(
        () => [
            column.accessor('code', {
                header: t('Code'),
                cell: (info) => <span className="font-mono text-xs">{info.getValue()}</span>,
            }),
            column.accessor('name', {
                header: t('Name'),
                cell: ({ row }) => (
                    <Link
                        className="font-medium underline-offset-4 hover:underline"
                        href={`/platform/tenants/${row.original.id}`}
                    >
                        {row.original.name}
                    </Link>
                ),
            }),
            column.accessor('status', {
                header: t('Status'),
                cell: ({ getValue }) => <TenantStatusBadge status={getValue()} />,
            }),
            column.accessor('plan', {
                header: t('Plan'),
                cell: (info) => t(info.getValue() || 'free'),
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
        [t, formatDateTime],
    );

    return (
        <Page
            title={t('Tenants')}
            actions={
                manage && (
                    <Button asChild>
                        <Link href="/platform/tenants/create">{t('New tenant')}</Link>
                    </Button>
                )
            }
        >
            <div className="space-y-4">
                <ListFilters
                    list={list}
                    search="q"
                    searchPlaceholder={t('Code, name, or domain')}
                    fields={{
                        status: {
                            label: t('Status'),
                            display: (value) => t(value.charAt(0).toUpperCase() + value.slice(1)),
                        },
                        plan: { label: t('Plan'), display: (value) => t(value) },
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
                    <FilterField id="plan" label={t('Plan')}>
                        <Combobox
                            id="plan"
                            className="w-40"
                            clearable
                            placeholder={t('All plans')}
                            options={plans.map((name) => ({ value: name, label: t(name) }))}
                            value={list.values.plan}
                            onChange={(value) => list.set({ plan: value })}
                        />
                    </FilterField>
                </ListFilters>
                <DataTable
                    columns={columns}
                    data={tenants.data}
                    {...list.tableSort}
                    empty={list.active.length > 0 ? t('No results match your filters.') : t('No tenants.')}
                />
                <Pagination paginator={tenants} />
            </div>
        </Page>
    );
}
