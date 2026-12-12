import { Link, usePoll } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useEffect, useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';

type ExportRow = {
    id: number;
    kind: string;
    status: string;
    rows: number;
    truncated?: boolean;
    error?: string | null;
    created_at: string;
};

const column = createColumnHelper<ExportRow>();

function statusVariant(status: string): 'success' | 'secondary' | 'outline' {
    if (status === 'ready') return 'success';
    if (status === 'failed') return 'outline';
    return 'secondary';
}

export default function ExportsIndex({ exports: rows }: { exports: ExportRow[] }) {
    const t = useT();
    const base = useBase();
    const formatDateTime = useFormatDateTime();
    const busy = rows.some((row) => row.status === 'queued' || row.status === 'running');
    const poll = usePoll(3000, { only: ['exports'] }, { autoStart: false });

    useEffect(() => {
        if (busy) poll.start();
        else poll.stop();
        return poll.stop;
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [busy]);

    const columns = useMemo(
        () => [
            column.accessor('kind', {
                header: t('Kind'),
                cell: (info) => t(info.getValue()),
            }),
            column.accessor('status', {
                header: t('Status'),
                cell: (info) => {
                    const status = info.getValue();
                    return (
                        <Badge
                            variant={statusVariant(status)}
                            className={status === 'failed' ? 'border-transparent bg-red-100 text-red-800' : undefined}
                        >
                            {t(status)}
                        </Badge>
                    );
                },
            }),
            column.accessor('rows', {
                header: t('Rows'),
                cell: ({ row }) =>
                    row.original.truncated ? (
                        <span title={t('More rows matched than an export holds.')}>
                            {t('Only the first {count} rows', { count: row.original.rows })}
                        </span>
                    ) : (
                        row.original.rows
                    ),
            }),
            column.accessor('created_at', {
                header: t('Created'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            column.display({
                id: 'actions',
                header: t('Actions'),
                cell: ({ row }) => (
                    <div className="flex max-w-sm flex-col items-start gap-2 break-words">
                        {row.original.status === 'ready' ? (
                            <Button asChild variant="outline" size="sm">
                                <a href={`${base}/exports/${row.original.id}/download`}>{t('Download')}</a>
                            </Button>
                        ) : null}
                        {row.original.error ? (
                            <p className="text-sm break-words text-red-700">{row.original.error}</p>
                        ) : null}
                    </div>
                ),
            }),
        ],
        [base, formatDateTime, t],
    );

    return (
        <Page title={t('Exports')}>
            <div className="space-y-4">
                <DataTable columns={columns} data={rows} empty={t('No exports yet.')} />
                <Button asChild variant="outline">
                    <Link href={`${base}/operation-logs`}>{t('Operation logs')}</Link>
                </Button>
            </div>
        </Page>
    );
}
