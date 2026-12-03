import { Link } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { Pagination } from '@/components/pagination';
import { TenantStatusBadge } from '@/components/tenant-status-badge';
import { Button } from '@/components/ui/button';
import { Page } from '@/components/page';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';
import type { Paginator, Tenant } from '@/types';

const column = createColumnHelper<Tenant>();

export default function TenantsIndex({ tenants }: { tenants: Paginator<Tenant> }) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const manage = useCan()('platform.tenants.manage');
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
                <DataTable columns={columns} data={tenants.data} empty="No tenants." />
                <Pagination paginator={tenants} />
            </div>
        </Page>
    );
}
