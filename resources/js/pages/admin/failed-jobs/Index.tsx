import { router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { DataTable } from '@/components/data-table';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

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
    const { busy, confirmThen } = useVisitLock();

    async function retry(job: FailedJob) {
        await confirmThen(
            () =>
                confirm({
                    title: t('Retry this failed job?'),
                    description: t('It is pushed back onto the queue and runs again.'),
                    confirmLabel: t('Retry'),
                }),
            (opts) => router.post(`${base}/failed-jobs/${encodeURIComponent(job.id)}/retry`, {}, opts),
        );
    }

    async function discard(job: FailedJob) {
        await confirmThen(
            () =>
                confirm({
                    title: t('Discard this failed job?'),
                    description: t("This can't be undone."),
                    confirmLabel: t('Discard'),
                    destructive: true,
                }),
            (opts) => router.delete(`${base}/failed-jobs/${encodeURIComponent(job.id)}`, opts),
        );
    }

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
                    <span className="block max-w-md text-red-600 md:truncate" title={info.getValue() || undefined}>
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
                    <div className="flex flex-wrap gap-2">
                        <Button size="sm" variant="outline" disabled={busy} onClick={() => retry(row.original)}>
                            {t('Retry')}
                        </Button>
                        <Button size="sm" variant="destructive" disabled={busy} onClick={() => discard(row.original)}>
                            {t('Discard')}
                        </Button>
                    </div>
                ),
            }),
        ],
        // eslint-disable-next-line react-hooks/exhaustive-deps
        [busy, formatDateTime, t],
    );

    return (
        <Page title={t('Failed jobs')}>
            {!enabled ? (
                <p className="text-sm text-zinc-500 dark:text-zinc-400">
                    {t('Failed job storage is not enabled for this queue driver.')}
                </p>
            ) : (
                <DataTable columns={columns} data={jobs} />
            )}
        </Page>
    );
}
