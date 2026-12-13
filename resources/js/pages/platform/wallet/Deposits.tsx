import { Link, useForm } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useState, type FormEvent } from 'react';

import { DataTable } from '@/components/data-table';
import { Combobox } from '@/components/combobox';
import { FilterField, ListFilters } from '@/components/list-filters';
import { TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter, DialogTitle } from '@/components/ui/dialog';
import { useFormatAmount } from '@/lib/amount';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { listEmptyMessage, useListQuery } from '@/lib/list-query';
import { useCan } from '@/lib/utils';
import type { Paginator } from '@/types';

type Deposit = {
    id: number;
    tenant_id: number;
    tenant_code: string;
    currency: string;
    scale: number;
    amount: number;
    note: string;
    reference: string;
    proof_media_id: number | null;
    tx_hash: string;
    status: 'pending' | 'approved' | 'rejected' | 'cancelled';
    requester: string;
    review_note: string;
    reviewed_by: string;
    created_at: string;
};

const column = createColumnHelper<Deposit>();

export default function DepositsIndex({
    items,
    q = '',
    status = '',
}: {
    items: Paginator<Deposit>;
    q?: string;
    status?: string;
}) {
    const t = useT();
    const canManage = useCan()('wallet.manage');
    const formatDateTime = useFormatDateTime();
    const formatAmount = useFormatAmount();
    const list = useListQuery('/platform/wallet/deposits', { q, status });
    const [review, setReview] = useState<{ id: number; approve: boolean } | null>(null);
    const form = useForm({ review_note: '' });

    const columns = useMemo(
        () => [
            column.accessor('tenant_code', {
                header: t('Tenant'),
                cell: ({ row }) => (
                    <Link
                        className="font-mono text-xs underline-offset-4 hover:underline"
                        href={`/platform/tenants/${row.original.tenant_id}/wallet`}
                    >
                        {row.original.tenant_code}
                    </Link>
                ),
            }),
            column.accessor('created_at', {
                header: t('Date'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            column.display({
                id: 'amount',
                header: t('Amount'),
                cell: ({ row }) => (
                    <span className="tabular-nums">
                        {formatAmount(
                            row.original.amount * Math.max(row.original.scale, 1),
                            row.original.scale,
                            row.original.currency,
                        )}
                    </span>
                ),
            }),
            column.accessor('reference', {
                header: t('Bank reference'),
                cell: (info) => info.getValue() || '—',
            }),
            column.accessor('tx_hash', { header: t('Transaction hash'), cell: (info) => info.getValue() || '—' }),
            column.accessor('proof_media_id', {
                header: t('Proof file'),
                cell: ({ row: { original: r } }) =>
                    r.proof_media_id ? (
                        <a
                            className="underline"
                            target="_blank"
                            rel="noreferrer"
                            href={`/platform/wallet/deposits/${r.id}/proof/${r.proof_media_id}`}
                        >
                            {t('View proof')}
                        </a>
                    ) : (
                        '—'
                    ),
            }),
            column.accessor('note', {
                header: t('Note'),
                cell: (info) => info.getValue() || '—',
            }),
            column.accessor('requester', {
                header: t('Requester'),
                cell: (info) => info.getValue() || '—',
            }),
            column.accessor('status', {
                header: t('Status'),
                cell: (info) => {
                    const value = info.getValue();
                    const variant = value === 'approved' ? 'success' : value === 'pending' ? 'default' : 'secondary';
                    const label =
                        value === 'pending'
                            ? t('Pending review')
                            : value === 'approved'
                              ? t('Approved')
                              : value === 'rejected'
                                ? t('Rejected')
                                : t('Cancelled');
                    return <Badge variant={variant}>{label}</Badge>;
                },
            }),
            column.display({
                id: 'review',
                header: t('Review'),
                cell: ({ row: { original: r } }) =>
                    r.reviewed_by || r.review_note ? (
                        <span className="text-xs text-zinc-500">
                            {r.reviewed_by || '—'}
                            {r.review_note ? ` · ${r.review_note}` : ''}
                        </span>
                    ) : (
                        '—'
                    ),
            }),
            ...(canManage
                ? [
                      column.display({
                          id: 'actions',
                          header: t('Actions'),
                          cell: ({ row }) =>
                              row.original.status === 'pending' ? (
                                  <div className="flex flex-wrap gap-2">
                                      <Button
                                          size="sm"
                                          onClick={() => {
                                              form.setData('review_note', '');
                                              form.clearErrors();
                                              setReview({ id: row.original.id, approve: true });
                                          }}
                                      >
                                          {t('Approve')}
                                      </Button>
                                      <Button
                                          size="sm"
                                          variant="outline"
                                          onClick={() => {
                                              form.setData('review_note', '');
                                              form.clearErrors();
                                              setReview({ id: row.original.id, approve: false });
                                          }}
                                      >
                                          {t('Reject')}
                                      </Button>
                                  </div>
                              ) : (
                                  '—'
                              ),
                      }),
                  ]
                : []),
        ],
        [canManage, form, formatAmount, formatDateTime, t],
    );

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!review) return;
        const path = review.approve
            ? `/platform/wallet/deposits/${review.id}/approval`
            : `/platform/wallet/deposits/${review.id}/rejection`;
        form.post(path, {
            onSuccess: () => {
                setReview(null);
                form.setData('review_note', '');
                form.clearErrors();
            },
        });
    }

    return (
        <Page title={t('Deposit requests')}>
            <div className="space-y-2">
                <ListFilters
                    list={list}
                    search="q"
                    searchPlaceholder={t('Tenant code starts with…')}
                    fields={{
                        status: {
                            label: t('Status'),
                            display: (value) =>
                                value === 'pending'
                                    ? t('Pending review')
                                    : value === 'approved'
                                      ? t('Approved')
                                      : value === 'rejected'
                                        ? t('Rejected')
                                        : value === 'cancelled'
                                          ? t('Cancelled')
                                          : t('All statuses'),
                        },
                    }}
                >
                    <FilterField id="filter-status" label={t('Status')}>
                        <Combobox
                            id="filter-status"
                            className="h-8 min-h-8 w-full sm:w-44"
                            clearable
                            placeholder={t('All statuses')}
                            options={[
                                { value: 'pending', label: t('Pending review') },
                                { value: 'approved', label: t('Approved') },
                                { value: 'rejected', label: t('Rejected') },
                                { value: 'cancelled', label: t('Cancelled') },
                            ]}
                            value={list.values.status}
                            onChange={(status) => list.set({ status })}
                        />
                    </FilterField>
                </ListFilters>
                <DataTable
                    columns={columns}
                    data={items.data}
                    onRefresh={list.refresh}
                    loading={list.pending}
                    empty={listEmptyMessage(t, list, { empty: t('No deposit requests yet.') })}
                />
                <Pagination paginator={items} />
            </div>

            <Dialog open={review !== null} onOpenChange={(next) => !next && setReview(null)}>
                <DialogContent className="max-w-md">
                    <DialogTitle>{review?.approve ? t('Approve deposit') : t('Reject deposit')}</DialogTitle>
                    <form className="mt-4 space-y-3" onSubmit={submit}>
                        <TextField
                            id="review_note"
                            label={t('Review note')}
                            value={form.data.review_note}
                            onChange={(e) => form.setData('review_note', e.target.value)}
                            error={form.errors.review_note}
                        />
                        <DialogFooter>
                            <Button type="button" variant="outline" onClick={() => setReview(null)}>
                                {t('Cancel')}
                            </Button>
                            <Button disabled={form.processing}>{review?.approve ? t('Approve') : t('Reject')}</Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>
        </Page>
    );
}
