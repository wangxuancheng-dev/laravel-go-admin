import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { Pagination } from '@/components/pagination';
import { Badge } from '@/components/ui/badge';
import { Page } from '@/components/page';
import { useFormatDateTime, useT } from '@/lib/i18n';
import type { OperationLog, Paginator } from '@/types';

const columnHelper = createColumnHelper<OperationLog>();

export default function LogsIndex({ logs }: { logs: Paginator<OperationLog> }) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const columns = useMemo(
        () => [
            columnHelper.accessor('id', { header: 'ID' }),
            columnHelper.accessor('method', {
                header: t('Method'),
                cell: (info) => <Badge variant="secondary">{info.getValue()}</Badge>,
            }),
            columnHelper.accessor('path', {
                header: t('Path'),
                cell: (info) => <span className="font-mono text-xs">{info.getValue()}</span>,
            }),
            columnHelper.accessor((row) => row.user?.email ?? '-', { id: 'user', header: t('User') }),
            columnHelper.accessor('ip', { header: 'IP', cell: (info) => info.getValue() || '-' }),
            columnHelper.accessor('status', {
                header: t('Status'),
                cell: (info) => (
                    <span className={info.getValue() >= 400 ? 'text-red-600' : 'text-zinc-700'}>{info.getValue()}</span>
                ),
            }),
            columnHelper.accessor('created_at', {
                header: t('Time'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
        ],
        [t, formatDateTime],
    );

    return (
        <Page title={t('Operation logs')}>
            <div className="space-y-4">
                <DataTable columns={columns} data={logs.data ?? []} />
                <Pagination paginator={logs} />
            </div>
        </Page>
    );
}
