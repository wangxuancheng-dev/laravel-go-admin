import { Link, router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useState, type FormEvent } from 'react';

import { Combobox } from '@/components/combobox';
import { DataTable } from '@/components/data-table';
import { Pagination } from '@/components/pagination';
import { TenantStatusBadge } from '@/components/tenant-status-badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Page } from '@/components/page';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';
import type { Paginator, Tenant } from '@/types';

const column = createColumnHelper<Tenant>();

export default function TenantsIndex({
    tenants,
    q = '',
    status = '',
    plan = '',
    plans = [],
}: {
    tenants: Paginator<Tenant>;
    q?: string;
    status?: string;
    plan?: string;
    plans?: string[];
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const manage = useCan()('platform.tenants.manage');
    const [search, setSearch] = useState(q);
    const [filterStatus, setFilterStatus] = useState(status);
    const [filterPlan, setFilterPlan] = useState(plan);
    const filtered = Boolean(q || status || plan);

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

    function applyFilter(event: FormEvent) {
        event.preventDefault();
        router.get(
            '/platform/tenants',
            {
                q: search.trim() || undefined,
                status: filterStatus || undefined,
                plan: filterPlan.trim() || undefined,
            },
            { preserveState: true },
        );
    }

    function clearFilter() {
        setSearch('');
        setFilterStatus('');
        setFilterPlan('');
        router.get('/platform/tenants', {}, { preserveState: true });
    }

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
                <form className="flex flex-wrap items-end gap-3" onSubmit={applyFilter}>
                    <div className="space-y-1">
                        <Label htmlFor="q">{t('Search')}</Label>
                        <Input
                            id="q"
                            type="search"
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                            placeholder={t('Code, name, or domain')}
                            className="w-56"
                        />
                    </div>
                    <div className="space-y-1">
                        <Label htmlFor="status">{t('Status')}</Label>
                        <select
                            id="status"
                            className="flex h-9 min-w-36 rounded-md border border-zinc-200 bg-white px-3 text-sm"
                            value={filterStatus}
                            onChange={(e) => setFilterStatus(e.target.value)}
                        >
                            <option value="">{t('All statuses')}</option>
                            <option value="pending">{t('Pending')}</option>
                            <option value="ready">{t('Ready')}</option>
                            <option value="suspended">{t('Suspended')}</option>
                        </select>
                    </div>
                    <div className="space-y-1">
                        <Label htmlFor="plan">{t('Plan')}</Label>
                        <Combobox
                            id="plan"
                            className="w-40"
                            clearable
                            placeholder={t('All plans')}
                            options={plans.map((name) => ({ value: name, label: t(name) }))}
                            value={filterPlan}
                            onChange={setFilterPlan}
                        />
                    </div>
                    <Button type="submit" size="sm">
                        {t('Filter')}
                    </Button>
                    <Button type="button" size="sm" variant="outline" onClick={clearFilter}>
                        {t('Clear')}
                    </Button>
                </form>
                <DataTable
                    columns={columns}
                    data={tenants.data}
                    empty={filtered ? t('No results match your filters.') : t('No tenants.')}
                />
                <Pagination paginator={tenants} />
            </div>
        </Page>
    );
}
