import { router, useForm } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useState, type FormEvent } from 'react';

import { DataTable } from '@/components/data-table';
import { SelectField, SwitchField, TextareaField, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { PaymentsNav } from '@/components/payments-nav';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from '@/components/ui/dialog';
import { useFormatAmount } from '@/lib/amount';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

type PaymentRow = {
    id: number;
    provider: string;
    source: string;
    source_id: string;
    status: string;
    amount: number;
    currency: string;
    scale: number;
    refunded: number;
    paid_at: string | null;
    created_at: string;
    can_refund: boolean;
    refund_on_api: boolean;
};

const columnHelper = createColumnHelper<PaymentRow>();

const statuses = ['pending', 'paid', 'failed', 'refunded'];

function statusVariant(status: string) {
    if (status === 'paid') return 'success' as const;
    if (status === 'failed') return 'outline' as const;
    return 'secondary' as const;
}

export default function PaymentsIndex({ payments = [], status = '' }: { payments?: PaymentRow[]; status?: string }) {
    const t = useT();
    const base = useBase();
    const can = useCan();
    const canManage = can('payments.manage');
    const formatDateTime = useFormatDateTime();
    const formatAmount = useFormatAmount();
    const { busy } = useVisitLock();
    const [refunding, setRefunding] = useState<PaymentRow | null>(null);
    const form = useForm({ amount: '', reason: '', manual: false });

    function openRefund(row: PaymentRow) {
        form.setData({ amount: '', reason: '', manual: !row.refund_on_api });
        form.clearErrors();
        setRefunding(row);
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!refunding) return;
        form.transform((data) => ({ ...data, amount: Number(data.amount || 0) }));
        form.post(`${base}/payments/${refunding.id}/refund`, { onSuccess: () => setRefunding(null) });
    }

    const columns = useMemo(
        () => [
            columnHelper.accessor('id', { header: '#' }),
            columnHelper.accessor('provider', {
                header: t('Provider'),
                cell: (info) => <span className="font-mono text-xs">{info.getValue()}</span>,
            }),
            columnHelper.display({
                id: 'source',
                header: t('Source'),
                cell: ({ row }) => (
                    <span className="break-all">
                        {row.original.source}
                        {row.original.source_id ? ` · ${row.original.source_id}` : ''}
                    </span>
                ),
            }),
            columnHelper.display({
                id: 'amount',
                header: t('Amount'),
                cell: ({ row }) => (
                    <span className="tabular-nums">
                        {formatAmount(row.original.amount, row.original.scale, row.original.currency)}
                    </span>
                ),
            }),
            columnHelper.display({
                id: 'refunded',
                header: t('Refunded'),
                cell: ({ row }) =>
                    row.original.refunded > 0 ? (
                        <span className="tabular-nums">
                            {formatAmount(row.original.refunded, row.original.scale, row.original.currency)}
                        </span>
                    ) : (
                        '—'
                    ),
            }),
            columnHelper.accessor('status', {
                header: t('Status'),
                cell: (info) => <Badge variant={statusVariant(info.getValue())}>{t(info.getValue())}</Badge>,
            }),
            columnHelper.accessor('created_at', {
                header: t('Created'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            ...(canManage
                ? [
                      columnHelper.display({
                          id: 'actions',
                          header: t('Actions'),
                          cell: ({ row }) =>
                              row.original.can_refund ? (
                                  <Button
                                      size="sm"
                                      variant="outline"
                                      disabled={busy}
                                      onClick={() => openRefund(row.original)}
                                  >
                                      {t('Refund')}
                                  </Button>
                              ) : null,
                      }),
                  ]
                : []),
        ],
        // eslint-disable-next-line react-hooks/exhaustive-deps
        [busy, canManage, t, formatAmount, formatDateTime],
    );

    const statusOptions = useMemo(() => statuses.map((value) => ({ value, label: t(value) })), [t]);

    return (
        <Page title={t('Payments')}>
            <PaymentsNav active="payments" />
            <div className="space-y-4">
                <div className="flex flex-wrap items-end justify-between gap-3">
                    <div className="w-48">
                        <SelectField
                            id="status"
                            label={t('Status')}
                            value={status}
                            allowEmpty
                            onChange={(value) =>
                                router.get(`${base}/payments`, value ? { status: value } : {}, {
                                    preserveState: true,
                                    replace: true,
                                })
                            }
                            options={statusOptions}
                        />
                    </div>
                    {canManage ? (
                        <Button
                            variant="outline"
                            disabled={busy}
                            onClick={() => router.post(`${base}/payments/reconcile`)}
                        >
                            {t('Check pending payments')}
                        </Button>
                    ) : null}
                </div>
                <DataTable columns={columns} data={payments} empty={t('No payments yet.')} />
            </div>

            <Dialog open={refunding !== null} onOpenChange={(open) => !open && setRefunding(null)}>
                <DialogContent>
                    <DialogTitle>{t('Refund payment #{id}', { id: refunding?.id ?? '' })}</DialogTitle>
                    {refunding ? (
                        <DialogDescription>
                            {t('Left to refund: {amount}', {
                                amount: formatAmount(
                                    refunding.amount - refunding.refunded,
                                    refunding.scale,
                                    refunding.currency,
                                ),
                            })}
                        </DialogDescription>
                    ) : null}
                    <form className="mt-4 space-y-4" autoComplete="off" onSubmit={submit}>
                        <TextField
                            id="refund-amount"
                            label={t('Amount')}
                            type="number"
                            min={0}
                            step={1}
                            value={form.data.amount}
                            onChange={(e) => form.setData('amount', e.target.value)}
                            error={form.errors.amount}
                            hint={t('Leave blank to refund everything left.')}
                        />
                        <TextareaField
                            id="refund-reason"
                            label={t('Reason')}
                            value={form.data.reason}
                            onChange={(e) => form.setData('reason', e.target.value)}
                            error={form.errors.reason}
                        />
                        {refunding?.refund_on_api ? (
                            <SwitchField
                                id="refund-manual"
                                label={t('Already refunded outside the channel')}
                                checked={form.data.manual}
                                onCheckedChange={(checked) => form.setData('manual', checked)}
                            />
                        ) : (
                            <p className="text-sm text-zinc-600 dark:text-zinc-400">
                                {t(
                                    "This channel has no refund API. The refund is recorded here; send the money from the channel's dashboard.",
                                )}
                            </p>
                        )}
                        <DialogFooter>
                            <Button type="button" variant="outline" onClick={() => setRefunding(null)}>
                                {t('Cancel')}
                            </Button>
                            <Button disabled={form.processing}>{t('Refund')}</Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>
        </Page>
    );
}
