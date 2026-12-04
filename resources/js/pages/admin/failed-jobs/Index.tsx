import { router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { DataTable } from '@/components/data-table';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';

type FailedJob = {
    id: string;
    name: string;
    connection: string;
    queue: string;
    error: string;
    failed_at: string;
};

const column = createColumnHelper<FailedJob>();

export default function FailedJobsIndex({ jobs, enabled = true }: { jobs: FailedJob[]; enabled?: boolean }) {
    const t = useT();
    const base = useBase();
    const confirm = useConfirm();
    const formatDateTime = useFormatDateTime();

    const columns = useMemo(
        () => [
            column.accessor('name', {
                header: t('Job'),
                cell: (info) => <span className="font-mono text-xs">{info.getValue() || '-'}</span>,
            }),
            column.accessor('queue', { header: t('Queue') }),
            column.accessor('connection', { header: t('Connection') }),
            column.accessor('error', {
                header: t('Error'),
                cell: (info) => (
                    <span className="block max-w-md truncate text-red-600" title={info.getValue()}>
                        {info.getValue() || '-'}
                    </span>
                ),
            }),
            column.accessor('failed_at', {
                header: t('Failed at'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            column.display({
                id: 'actions',
                header: t('Actions'),
                cell: ({ row }) => (
                    <div className="flex gap-2">
                        <Button
                            size="sm"
                            variant="outline"
                            onClick={async () => {
                                const ok = await confirm({
                                    title: t('Retry this failed job?'),
                                    description: t('It is pushed back onto the queue and runs again.'),
                                    confirmLabel: t('Retry'),
                                });
                                if (ok) {
                                    router.post(
                                        `${base}/failed-jobs/${encodeURIComponent(row.original.id)}/retry`,
                                        {},
                                        { preserveScroll: true },
                                    );
                                }
                            }}
                        >
                            {t('Retry')}
                        </Button>
                        <Button
                            size="sm"
                            variant="destructive"
                            onClick={async () => {
                                const ok = await confirm({
                                    title: t('Discard this failed job?'),
                                    description: t("This can't be undone."),
                                    confirmLabel: t('Discard'),
                                    destructive: true,
                                });
                                if (ok) {
                                    router.delete(`${base}/failed-jobs/${encodeURIComponent(row.original.id)}`, {
                                        preserveScroll: true,
                                    });
                                }
                            }}
                        >
                            {t('Discard')}
                        </Button>
                    </div>
                ),
            }),
        ],
        [base, confirm, formatDateTime, t],
    );

    return (
        <Page title={t('Failed jobs')}>
            <div className="space-y-4">
                {!enabled ? (
                    <p className="text-sm text-zinc-600">{t('Failed job storage is disabled for this app.')}</p>
                ) : (
                    <p className="text-sm text-zinc-600">
                        {t('Permanently failed queue jobs appear here. Retry pushes them back onto the queue.')}
                    </p>
                )}
                <DataTable columns={columns} data={jobs} empty={t('No failed jobs.')} />
            </div>
        </Page>
    );
}
