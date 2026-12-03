import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { Pagination } from '@/components/pagination';
import { Page } from '@/components/page';
import { useFormatDateTime, useT } from '@/lib/i18n';
import type { Paginator } from '@/types';

type SecurityLog = {
    id: number;
    event: string;
    email?: string | null;
    ip?: string | null;
    meta?: string | null;
    created_at: string;
    user?: { email?: string } | null;
};

const columnHelper = createColumnHelper<SecurityLog>();

export default function SecurityLogsIndex({ logs }: { logs: Paginator<SecurityLog> }) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const columns = useMemo(
        () => [
            columnHelper.accessor('event', { header: t('Event') }),
            columnHelper.accessor((row) => row.email || row.user?.email || '-', { id: 'email', header: t('Email') }),
            columnHelper.accessor('ip', { header: 'IP', cell: (info) => info.getValue() || '-' }),
            columnHelper.accessor('created_at', {
                header: t('Time'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            columnHelper.accessor((row) => row.meta ?? '', {
                id: 'meta',
                header: t('Details'),
                cell: (info) => {
                    const value = info.getValue();
                    if (!value) return '-';
                    return (
                        <span className="block max-w-xs truncate font-mono text-[11px] text-zinc-500" title={value}>
                            {value}
                        </span>
                    );
                },
            }),
        ],
        [t, formatDateTime],
    );

    return (
        <Page title={t('Security logs')}>
            <div className="space-y-4">
                <p className="text-sm text-zinc-600">
                    {t('Login, logout, 2FA, passkey, and impersonation events. Kept longer than operation logs.')}
                </p>
                <DataTable columns={columns} data={logs.data ?? []} />
                <Pagination paginator={logs} />
            </div>
        </Page>
    );
}
