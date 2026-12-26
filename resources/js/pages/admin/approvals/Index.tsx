import { Link, router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';

import { DataTable } from '@/components/data-table';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import type { Paginator } from '@/types';

type Approval = {
    id: number;
    label: string;
    summary: string;
    reason: string;
    href: string;
    status: 'pending' | 'running' | 'approved' | 'rejected' | 'cancelled' | 'failed';
    requester: string;
    decider: string;
    error: string;
    mine: boolean;
    created_at: string;
};

const statuses = {
    pending: { label: 'Waiting for approval', variant: 'default' },
    running: { label: 'In progress', variant: 'default' },
    approved: { label: 'Approved', variant: 'success' },
    rejected: { label: 'Rejected', variant: 'secondary' },
    cancelled: { label: 'Cancelled', variant: 'secondary' },
    failed: { label: 'Failed', variant: 'secondary' },
} as const;

const column = createColumnHelper<Approval>();

export default function ApprovalsIndex({
    items,
    impersonating,
}: {
    items: Paginator<Approval>;
    impersonating: boolean;
}) {
    const t = useT();
    const base = useBase();
    const formatDateTime = useFormatDateTime();
    const { busy, confirmThen } = useVisitLock();

    function approve(row: Approval) {
        void confirmThen(
            { title: t('Approve this request?'), description: row.summary, confirmLabel: t('Approve') },
            (opts) => router.post(`${base}/approvals/${row.id}/approval`, {}, opts),
        );
    }

    function reject(row: Approval) {
        void confirmThen(
            {
                title: t('Reject this request?'),
                description: row.summary,
                confirmLabel: t('Reject'),
                destructive: true,
            },
            (opts) => router.post(`${base}/approvals/${row.id}/rejection`, {}, opts),
        );
    }

    function cancel(row: Approval) {
        void confirmThen(
            {
                title: t('Cancel this request?'),
                description: row.summary,
                confirmLabel: t('Cancel request'),
                destructive: true,
            },
            (opts) => router.delete(`${base}/approvals/${row.id}`, opts),
        );
    }

    const columns = [
        column.accessor('created_at', { header: t('Date'), cell: (info) => formatDateTime(info.getValue()) }),
        column.accessor('label', { header: t('Action') }),
        column.accessor('summary', {
            header: t('Request'),
            cell: ({ row: { original: r } }) => (
                <div className="space-y-0.5">
                    <Link className="underline-offset-4 hover:underline" href={r.href}>
                        {r.summary}
                    </Link>
                    {r.reason ? <p className="text-xs text-zinc-500">{r.reason}</p> : null}
                </div>
            ),
        }),
        column.accessor('requester', { header: t('Requester') }),
        column.accessor('status', {
            header: t('Status'),
            cell: ({ row: { original: r } }) => (
                <div className="space-y-0.5">
                    <Badge variant={statuses[r.status].variant}>{t(statuses[r.status].label)}</Badge>
                    {r.error ? <p className="text-xs text-red-600 dark:text-red-400">{r.error}</p> : null}
                </div>
            ),
        }),
        column.accessor('decider', { header: t('Decided by'), cell: (info) => info.getValue() || '—' }),
        column.display({
            id: 'actions',
            header: t('Actions'),
            cell: ({ row: { original: r } }) => {
                if (r.status !== 'pending') return null;
                if (r.mine) {
                    return (
                        <Button size="sm" variant="outline" disabled={busy} onClick={() => cancel(r)}>
                            {t('Cancel request')}
                        </Button>
                    );
                }
                return impersonating ? null : (
                    <div className="flex flex-wrap gap-2">
                        <Button size="sm" disabled={busy} onClick={() => approve(r)}>
                            {t('Approve')}
                        </Button>
                        <Button size="sm" variant="outline" disabled={busy} onClick={() => reject(r)}>
                            {t('Reject')}
                        </Button>
                    </div>
                );
            },
        }),
    ];

    return (
        <Page title={t('Approvals')}>
            <div className="space-y-2">
                <DataTable columns={columns} data={items.data} empty={t('No requests yet.')} />
                <Pagination paginator={items} />
            </div>
        </Page>
    );
}
