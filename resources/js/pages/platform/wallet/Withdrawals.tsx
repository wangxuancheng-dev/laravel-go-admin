import { Link, useForm } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useState, type FormEvent } from 'react';

import { DataTable } from '@/components/data-table';
import { FilterField, filterSelectClass, ListFilters } from '@/components/list-filters';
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

type Withdrawal = {
    id: number;
    tenant_id: number;
    tenant_code: string;
    currency: string;
    scale: number;
    amount: number;
    note: string;
    reference: string;
    proof_media_id: number | null;
    bank_code: string;
    account_name: string;
    account_no: string;
    address: string;
    status: 'pending' | 'approved' | 'rejected' | 'cancelled';
    payout_id: number | null;
    requester: string;
    review_note: string;
    reviewed_by: string;
    created_at: string;
};

type PayoutProduct = {
    id: number;
    name: string;
    provider: string;
    currency: string;
};

const column = createColumnHelper<Withdrawal>();

export default function WithdrawalsIndex({
    items,
    q = '',
    status = '',
    payout_products: payoutProducts = [],
}: {
    items: Paginator<Withdrawal>;
    q?: string;
    status?: string;
    payout_products?: PayoutProduct[];
}) {
    const t = useT();
    const canManage = useCan()('wallet.manage');
    const formatDateTime = useFormatDateTime();
    const formatAmount = useFormatAmount();
    const list = useListQuery('/platform/wallet/withdrawals', { q, status });
    const [review, setReview] = useState<{ row: Withdrawal; approve: boolean } | null>(null);
    const form = useForm({ review_note: '', payout_product_id: '' as string });
    const matchingProducts =
        review?.approve && review.row.address === ''
            ? payoutProducts.filter((p) => p.currency.toUpperCase() === review.row.currency.toUpperCase())
            : [];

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
            column.display({
                id: 'destination',
                header: t('Receiving account'),
                cell: ({ row: { original: r } }) =>
                    r.address ||
                    (r.bank_code ? [r.bank_code, r.account_name, r.account_no].join(' · ') : r.reference) ||
                    '—',
            }),
            column.accessor('proof_media_id', {
                header: t('Proof file'),
                cell: ({ row: { original: r } }) =>
                    r.proof_media_id ? (
                        <a
                            className="underline"
                            target="_blank"
                            rel="noreferrer"
                            href={`/platform/wallet/withdrawals/${r.id}/proof/${r.proof_media_id}`}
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
                                              form.setData({ review_note: '', payout_product_id: '' });
                                              form.clearErrors();
                                              setReview({ row: row.original, approve: true });
                                          }}
                                      >
                                          {t('Approve')}
                                      </Button>
                                      <Button
                                          size="sm"
                                          variant="outline"
                                          onClick={() => {
                                              form.setData({ review_note: '', payout_product_id: '' });
                                              form.clearErrors();
                                              setReview({ row: row.original, approve: false });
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
            ? `/platform/wallet/withdrawals/${review.row.id}/approval`
            : `/platform/wallet/withdrawals/${review.row.id}/rejection`;
        if (review.approve) {
            form.transform((data) => ({
                review_note: data.review_note,
                payout_product_id: data.payout_product_id ? Number(data.payout_product_id) : null,
            }));
        }
        form.post(path, {
            onSuccess: () => {
                setReview(null);
                form.setData({ review_note: '', payout_product_id: '' });
                form.clearErrors();
            },
            onFinish: () => form.transform((data) => data),
        });
    }

    return (
        <Page title={t('Withdrawal requests')}>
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
                        <select
                            id="filter-status"
                            className={filterSelectClass}
                            value={list.values.status}
                            onChange={(e) => list.set({ status: e.target.value })}
                        >
                            <option value="">{t('All statuses')}</option>
                            <option value="pending">{t('Pending review')}</option>
                            <option value="approved">{t('Approved')}</option>
                            <option value="rejected">{t('Rejected')}</option>
                            <option value="cancelled">{t('Cancelled')}</option>
                        </select>
                    </FilterField>
                </ListFilters>
                <DataTable
                    columns={columns}
                    data={items.data}
                    onRefresh={list.refresh}
                    loading={list.pending}
                    empty={listEmptyMessage(t, list, { empty: t('No withdrawal requests yet.') })}
                />
                <Pagination paginator={items} />
            </div>

            <Dialog open={review !== null} onOpenChange={(next) => !next && setReview(null)}>
                <DialogContent className="max-w-md">
                    <DialogTitle>{review?.approve ? t('Approve withdrawal') : t('Reject withdrawal')}</DialogTitle>
                    <form className="mt-4 space-y-3" onSubmit={submit}>
                        <TextField
                            id="review_note"
                            label={t('Review note')}
                            value={form.data.review_note}
                            onChange={(e) => form.setData('review_note', e.target.value)}
                            error={form.errors.review_note}
                        />
                        {review?.approve && matchingProducts.length > 0 ? (
                            <div className="space-y-1.5">
                                <label htmlFor="payout_product_id" className="text-sm font-medium">
                                    {t('Payout product')}
                                </label>
                                <select
                                    id="payout_product_id"
                                    className={filterSelectClass}
                                    value={form.data.payout_product_id}
                                    onChange={(e) => form.setData('payout_product_id', e.target.value)}
                                >
                                    <option value="">{t('Ledger only (no channel payout)')}</option>
                                    {matchingProducts.map((product) => (
                                        <option key={product.id} value={String(product.id)}>
                                            {product.name} · {product.provider} · {product.currency}
                                        </option>
                                    ))}
                                </select>
                                {form.errors.payout_product_id ? (
                                    <p className="text-sm text-red-600">{form.errors.payout_product_id}</p>
                                ) : null}
                            </div>
                        ) : null}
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
