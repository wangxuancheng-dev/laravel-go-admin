import { router, useForm } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useState, type FormEvent } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { DataTable } from '@/components/data-table';
import { TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Dialog, DialogContent, DialogFooter, DialogTitle } from '@/components/ui/dialog';
import { useFormatAmount } from '@/lib/amount';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

type Account = { id: number; currency: string; scale: number; balance: number };

type Entry = {
    id: number;
    currency: string;
    scale: number;
    kind: 'credit' | 'debit';
    amount: number;
    balance_after: number;
    note: string;
    ref: string;
    created_at: string;
};

type Deposit = {
    id: number;
    currency: string;
    scale: number;
    amount: number;
    note: string;
    reference: string;
    status: 'pending' | 'approved' | 'rejected' | 'cancelled';
    requester: string;
    review_note: string;
    reviewed_by: string;
    created_at: string;
};

const entryColumns = createColumnHelper<Entry>();
const depositColumns = createColumnHelper<Deposit>();

const emptyDeposit = { currency: 'CNY', scale: '100', amount: '', note: '', reference: '' };

export default function WalletIndex({
    accounts = [],
    entries = [],
    deposits = [],
    can_top_up = false,
    can_request_deposit = false,
}: {
    accounts?: Account[];
    entries?: Entry[];
    deposits?: Deposit[];
    can_top_up?: boolean;
    can_request_deposit?: boolean;
}) {
    const t = useT();
    const base = useBase();
    const confirm = useConfirm();
    const { busy, confirmThen } = useVisitLock();
    const formatDateTime = useFormatDateTime();
    const formatAmount = useFormatAmount();
    const [open, setOpen] = useState(false);
    const form = useForm(emptyDeposit);
    form.transform((data) => ({
        currency: data.currency,
        scale: Number(data.scale) || 1,
        amount: Number(data.amount) || 0,
        note: data.note,
        reference: data.reference,
    }));

    const ledgerColumns = useMemo(
        () => [
            entryColumns.accessor('created_at', {
                header: t('Date'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            entryColumns.accessor('kind', {
                header: t('Type'),
                cell: (info) => (
                    <Badge variant={info.getValue() === 'credit' ? 'success' : 'secondary'}>
                        {info.getValue() === 'credit' ? t('Credit') : t('Debit')}
                    </Badge>
                ),
            }),
            entryColumns.display({
                id: 'amount',
                header: t('Amount'),
                cell: ({ row }) => (
                    <span className="tabular-nums">
                        {row.original.kind === 'credit' ? '+' : '−'}
                        {formatAmount(row.original.amount, row.original.scale, row.original.currency)}
                    </span>
                ),
            }),
            entryColumns.display({
                id: 'balance_after',
                header: t('Balance'),
                cell: ({ row }) => (
                    <span className="tabular-nums">
                        {formatAmount(row.original.balance_after, row.original.scale, row.original.currency)}
                    </span>
                ),
            }),
            entryColumns.accessor('note', { header: t('Note') }),
            entryColumns.accessor('ref', {
                header: t('Reference'),
                cell: (info) => <span className="font-mono text-xs">{info.getValue()}</span>,
            }),
        ],
        [t, formatAmount, formatDateTime],
    );

    const requestColumns = useMemo(
        () => [
            depositColumns.accessor('created_at', {
                header: t('Date'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            depositColumns.display({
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
            depositColumns.accessor('reference', {
                header: t('Bank reference'),
                cell: (info) => info.getValue() || '—',
            }),
            depositColumns.accessor('note', {
                header: t('Note'),
                cell: (info) => info.getValue() || '—',
            }),
            depositColumns.accessor('status', {
                header: t('Status'),
                cell: (info) => <DepositStatus status={info.getValue()} />,
            }),
            ...(can_request_deposit
                ? [
                      depositColumns.display({
                          id: 'actions',
                          header: t('Actions'),
                          cell: ({ row }) =>
                              row.original.status === 'pending' ? (
                                  <Button
                                      size="sm"
                                      variant="outline"
                                      disabled={busy}
                                      onClick={() =>
                                          confirmThen(
                                              () =>
                                                  confirm({
                                                      title: t('Cancel deposit request?'),
                                                      confirmLabel: t('Cancel request'),
                                                  }),
                                              (opts) => router.delete(`/wallet/deposits/${row.original.id}`, opts),
                                          )
                                      }
                                  >
                                      {t('Cancel')}
                                  </Button>
                              ) : null,
                      }),
                  ]
                : []),
        ],
        [busy, can_request_deposit, confirm, confirmThen, formatAmount, formatDateTime, t],
    );

    function close() {
        setOpen(false);
        form.setData(emptyDeposit);
        form.clearErrors();
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post('/wallet/deposits', { onSuccess: () => close() });
    }

    return (
        <Page
            title={t('Wallet')}
            actions={
                <div className="flex flex-wrap gap-2">
                    {can_request_deposit ? (
                        <Button type="button" variant="outline" onClick={() => setOpen(true)}>
                            {t('Request deposit')}
                        </Button>
                    ) : null}
                    {can_top_up ? (
                        <Button asChild>
                            <a href={`${base}/pay`}>{t('Top up')}</a>
                        </Button>
                    ) : null}
                </div>
            }
        >
            <div className="space-y-6">
                <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
                    {accounts.length === 0 ? (
                        <Card>
                            <CardContent className="pt-6 text-sm text-zinc-500">{t('No balance yet.')}</CardContent>
                        </Card>
                    ) : null}
                    {accounts.map((account) => (
                        <Card key={account.id}>
                            <CardHeader>
                                <CardTitle className="text-sm font-medium text-zinc-500">{account.currency}</CardTitle>
                            </CardHeader>
                            <CardContent>
                                <p className="text-2xl font-semibold tabular-nums">
                                    {formatAmount(account.balance, account.scale, account.currency)}
                                </p>
                            </CardContent>
                        </Card>
                    ))}
                </div>

                <div className="space-y-3">
                    <h2 className="text-sm font-medium text-zinc-700 dark:text-zinc-300">{t('Deposit requests')}</h2>
                    <DataTable columns={requestColumns} data={deposits} empty={t('No deposit requests yet.')} />
                </div>

                <div className="space-y-3">
                    <h2 className="text-sm font-medium text-zinc-700 dark:text-zinc-300">{t('Ledger')}</h2>
                    <DataTable columns={ledgerColumns} data={entries} empty={t('No ledger entries yet.')} />
                </div>
            </div>

            <Dialog open={open} onOpenChange={(next) => !next && close()}>
                <DialogContent className="max-w-lg">
                    <DialogTitle>{t('Request deposit')}</DialogTitle>
                    <form className="mt-4 grid gap-3 sm:grid-cols-2" autoComplete="off" onSubmit={submit}>
                        <TextField
                            id="currency"
                            label={t('Currency')}
                            value={form.data.currency}
                            onChange={(e) => form.setData('currency', e.target.value)}
                            error={form.errors.currency}
                        />
                        <TextField
                            id="scale"
                            label={t('Amount scale')}
                            type="number"
                            min={1}
                            value={form.data.scale}
                            onChange={(e) => form.setData('scale', e.target.value)}
                            error={form.errors.scale}
                        />
                        <TextField
                            id="amount"
                            label={t('Amount')}
                            type="number"
                            min={1}
                            value={form.data.amount}
                            onChange={(e) => form.setData('amount', e.target.value)}
                            error={form.errors.amount}
                        />
                        <TextField
                            id="reference"
                            label={t('Bank reference')}
                            value={form.data.reference}
                            onChange={(e) => form.setData('reference', e.target.value)}
                            error={form.errors.reference}
                        />
                        <div className="sm:col-span-2">
                            <TextField
                                id="note"
                                label={t('Note')}
                                value={form.data.note}
                                onChange={(e) => form.setData('note', e.target.value)}
                                error={form.errors.note}
                            />
                        </div>
                        <DialogFooter className="sm:col-span-2">
                            <Button type="button" variant="outline" onClick={close}>
                                {t('Cancel')}
                            </Button>
                            <Button disabled={form.processing}>{t('Submit request')}</Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>
        </Page>
    );
}

function DepositStatus({ status }: { status: Deposit['status'] }) {
    const t = useT();
    const variant = status === 'approved' ? 'success' : status === 'pending' ? 'default' : 'secondary';
    const label =
        status === 'pending'
            ? t('Pending review')
            : status === 'approved'
              ? t('Approved')
              : status === 'rejected'
                ? t('Rejected')
                : t('Cancelled');
    return <Badge variant={variant}>{label}</Badge>;
}
