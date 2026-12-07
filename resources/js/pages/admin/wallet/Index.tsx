import { router, useForm } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useState, type FormEvent } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { DataTable } from '@/components/data-table';
import { SelectField, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Dialog, DialogContent, DialogFooter, DialogTitle } from '@/components/ui/dialog';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { useFormatAmount } from '@/lib/amount';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import {
    defaultWalletCurrency,
    parseWalletCurrencyKey,
    walletAccountOptions,
    walletCurrencyKey,
    walletCurrencyOptions,
} from '@/lib/wallet-currency';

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

type RequestRow = {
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
const requestColumns = createColumnHelper<RequestRow>();

function emptyTransferForm(accounts: Account[] = [], accountsOnly = false) {
    const choice = accountsOnly
        ? defaultWalletCurrency(accounts)
        : defaultWalletCurrency(accounts.length ? accounts : undefined);
    return {
        currency_key: walletCurrencyKey(choice),
        amount: '',
        note: '',
        reference: '',
    };
}

export default function WalletIndex({
    accounts = [],
    entries = [],
    deposits = [],
    withdrawals = [],
    can_top_up = false,
    can_request_deposit = false,
    can_withdraw = false,
}: {
    accounts?: Account[];
    entries?: Entry[];
    deposits?: RequestRow[];
    withdrawals?: RequestRow[];
    can_top_up?: boolean;
    can_request_deposit?: boolean;
    can_withdraw?: boolean;
}) {
    const t = useT();
    const base = useBase();
    const confirm = useConfirm();
    const { busy, confirmThen } = useVisitLock();
    const formatDateTime = useFormatDateTime();
    const formatAmount = useFormatAmount();
    const canTopUp = can_top_up || can_request_deposit;
    const [topUpOpen, setTopUpOpen] = useState(false);
    const [withdrawOpen, setWithdrawOpen] = useState(false);
    const [topUpMode, setTopUpMode] = useState<'online' | 'review'>(can_request_deposit ? 'review' : 'online');

    const depositForm = useForm(emptyTransferForm(accounts));
    depositForm.transform((data) => {
        const choice = parseWalletCurrencyKey(data.currency_key);
        return {
            currency: choice.currency,
            scale: choice.scale,
            amount: Number(data.amount) || 0,
            note: data.note,
            reference: data.reference,
        };
    });

    const withdrawForm = useForm(emptyTransferForm(accounts, true));
    withdrawForm.transform((data) => {
        const choice = parseWalletCurrencyKey(data.currency_key);
        return {
            currency: choice.currency,
            scale: choice.scale,
            amount: Number(data.amount) || 0,
            note: data.note,
            reference: data.reference,
        };
    });

    const currencyOptions = useMemo(() => walletCurrencyOptions(accounts), [accounts]);
    const accountOptions = useMemo(
        () =>
            walletAccountOptions(accounts, (account) => {
                const withBalance = accounts.find(
                    (row) => row.currency === account.currency && row.scale === account.scale,
                );
                const balance = withBalance
                    ? formatAmount(withBalance.balance, withBalance.scale, withBalance.currency)
                    : account.currency;
                return `${account.currency} · ${balance}`;
            }),
        [accounts, formatAmount],
    );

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

    function requestTable(rows: RequestRow[], kind: 'deposit' | 'withdrawal', canCancel: boolean, empty: string) {
        const columns = [
            requestColumns.accessor('created_at', {
                header: t('Date'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            requestColumns.display({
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
            requestColumns.accessor('reference', {
                header: kind === 'deposit' ? t('Bank reference') : t('Receiving account'),
                cell: (info) => info.getValue() || '—',
            }),
            requestColumns.accessor('note', {
                header: t('Note'),
                cell: (info) => info.getValue() || '—',
            }),
            requestColumns.accessor('status', {
                header: t('Status'),
                cell: (info) => <RequestStatus status={info.getValue()} />,
            }),
            ...(canCancel
                ? [
                      requestColumns.display({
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
                                                      title:
                                                          kind === 'deposit'
                                                              ? t('Cancel deposit request?')
                                                              : t('Cancel withdrawal request?'),
                                                      confirmLabel: t('Cancel request'),
                                                  }),
                                              (opts) =>
                                                  router.delete(
                                                      `/wallet/${kind === 'deposit' ? 'deposits' : 'withdrawals'}/${row.original.id}`,
                                                      opts,
                                                  ),
                                          )
                                      }
                                  >
                                      {t('Cancel')}
                                  </Button>
                              ) : null,
                      }),
                  ]
                : []),
        ];
        return <DataTable columns={columns} data={rows} empty={empty} />;
    }

    function closeTopUp() {
        setTopUpOpen(false);
        depositForm.setData(emptyTransferForm(accounts));
        depositForm.clearErrors();
        setTopUpMode(can_request_deposit ? 'review' : 'online');
    }

    function closeWithdraw() {
        setWithdrawOpen(false);
        withdrawForm.setData(emptyTransferForm(accounts, true));
        withdrawForm.clearErrors();
    }

    function submitDeposit(event: FormEvent) {
        event.preventDefault();
        depositForm.post('/wallet/deposits', { onSuccess: () => closeTopUp() });
    }

    function submitWithdraw(event: FormEvent) {
        event.preventDefault();
        withdrawForm.post('/wallet/withdrawals', { onSuccess: () => closeWithdraw() });
    }

    function openTopUp() {
        setTopUpMode(can_request_deposit ? 'review' : 'online');
        depositForm.setData(emptyTransferForm(accounts));
        depositForm.clearErrors();
        setTopUpOpen(true);
    }

    const topUpModeOptions = useMemo(() => {
        const options: { value: string; label: string }[] = [];
        if (can_request_deposit) options.push({ value: 'review', label: t('Request review') });
        if (can_top_up) options.push({ value: 'online', label: t('Pay online') });
        return options;
    }, [can_request_deposit, can_top_up, t]);

    const pendingDeposits = useMemo(() => deposits.filter((row) => row.status === 'pending').length, [deposits]);
    const pendingWithdrawals = useMemo(
        () => withdrawals.filter((row) => row.status === 'pending').length,
        [withdrawals],
    );

    return (
        <Page
            title={t('Wallet')}
            actions={
                <div className="flex flex-wrap gap-2">
                    {can_withdraw ? (
                        <Button type="button" variant="outline" onClick={() => setWithdrawOpen(true)}>
                            {t('Withdraw')}
                        </Button>
                    ) : null}
                    {canTopUp ? (
                        <Button type="button" onClick={openTopUp}>
                            {t('Top up')}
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

                <Tabs defaultValue="ledger">
                    <TabsList>
                        <TabsTrigger value="ledger">{t('Ledger')}</TabsTrigger>
                        <TabsTrigger value="deposits">
                            {t('Deposit requests')}
                            {pendingDeposits > 0 ? (
                                <Badge className="ml-2" variant="default">
                                    {pendingDeposits}
                                </Badge>
                            ) : null}
                        </TabsTrigger>
                        <TabsTrigger value="withdrawals">
                            {t('Withdrawal requests')}
                            {pendingWithdrawals > 0 ? (
                                <Badge className="ml-2" variant="default">
                                    {pendingWithdrawals}
                                </Badge>
                            ) : null}
                        </TabsTrigger>
                    </TabsList>
                    <TabsContent value="ledger">
                        <DataTable columns={ledgerColumns} data={entries} empty={t('No ledger entries yet.')} />
                    </TabsContent>
                    <TabsContent value="deposits">
                        {requestTable(deposits, 'deposit', can_request_deposit, t('No deposit requests yet.'))}
                    </TabsContent>
                    <TabsContent value="withdrawals">
                        {requestTable(withdrawals, 'withdrawal', can_withdraw, t('No withdrawal requests yet.'))}
                    </TabsContent>
                </Tabs>
            </div>

            <Dialog open={topUpOpen} onOpenChange={(next) => !next && closeTopUp()}>
                <DialogContent className="max-w-lg">
                    <DialogTitle>{t('Top up')}</DialogTitle>
                    <div className="mt-4 space-y-4">
                        {topUpModeOptions.length > 1 ? (
                            <SelectField
                                id="top-up-mode"
                                label={t('Method')}
                                options={topUpModeOptions}
                                value={topUpMode}
                                onChange={(value) => setTopUpMode(value as 'online' | 'review')}
                            />
                        ) : null}

                        {topUpMode === 'online' && can_top_up ? (
                            <div className="space-y-3">
                                <p className="text-sm text-zinc-600 dark:text-zinc-400">
                                    {t('Continue on the payment page to pay with an enabled channel.')}
                                </p>
                                <DialogFooter>
                                    <Button type="button" variant="outline" onClick={closeTopUp}>
                                        {t('Cancel')}
                                    </Button>
                                    <Button asChild>
                                        <a href={`${base}/pay`}>{t('Open payment page')}</a>
                                    </Button>
                                </DialogFooter>
                            </div>
                        ) : null}

                        {topUpMode === 'review' && can_request_deposit ? (
                            <form className="grid gap-3 sm:grid-cols-2" autoComplete="off" onSubmit={submitDeposit}>
                                <SelectField
                                    id="deposit-currency"
                                    label={t('Currency')}
                                    options={currencyOptions}
                                    value={depositForm.data.currency_key}
                                    onChange={(value) => depositForm.setData('currency_key', value)}
                                    error={
                                        depositForm.errors.currency_key ||
                                        (depositForm.errors as Record<string, string | undefined>).currency ||
                                        (depositForm.errors as Record<string, string | undefined>).scale
                                    }
                                />
                                <TextField
                                    id="deposit-amount"
                                    label={t('Amount')}
                                    type="number"
                                    min={1}
                                    value={depositForm.data.amount}
                                    onChange={(e) => depositForm.setData('amount', e.target.value)}
                                    error={depositForm.errors.amount}
                                />
                                <TextField
                                    id="deposit-reference"
                                    label={t('Bank reference')}
                                    value={depositForm.data.reference}
                                    onChange={(e) => depositForm.setData('reference', e.target.value)}
                                    error={depositForm.errors.reference}
                                />
                                <div className="sm:col-span-2">
                                    <TextField
                                        id="deposit-note"
                                        label={t('Note')}
                                        value={depositForm.data.note}
                                        onChange={(e) => depositForm.setData('note', e.target.value)}
                                        error={depositForm.errors.note}
                                    />
                                </div>
                                <DialogFooter className="sm:col-span-2">
                                    <Button type="button" variant="outline" onClick={closeTopUp}>
                                        {t('Cancel')}
                                    </Button>
                                    <Button disabled={depositForm.processing}>{t('Submit request')}</Button>
                                </DialogFooter>
                            </form>
                        ) : null}
                    </div>
                </DialogContent>
            </Dialog>

            <Dialog open={withdrawOpen} onOpenChange={(next) => !next && closeWithdraw()}>
                <DialogContent className="max-w-lg">
                    <DialogTitle>{t('Withdraw')}</DialogTitle>
                    <form className="mt-4 grid gap-3 sm:grid-cols-2" autoComplete="off" onSubmit={submitWithdraw}>
                        <SelectField
                            id="withdraw-currency"
                            label={t('Currency')}
                            options={accountOptions}
                            value={withdrawForm.data.currency_key}
                            onChange={(value) => withdrawForm.setData('currency_key', value)}
                            error={
                                withdrawForm.errors.currency_key ||
                                (withdrawForm.errors as Record<string, string | undefined>).currency ||
                                (withdrawForm.errors as Record<string, string | undefined>).scale
                            }
                        />
                        <TextField
                            id="withdraw-amount"
                            label={t('Amount')}
                            type="number"
                            min={1}
                            value={withdrawForm.data.amount}
                            onChange={(e) => withdrawForm.setData('amount', e.target.value)}
                            error={withdrawForm.errors.amount}
                        />
                        <div className="sm:col-span-2">
                            <TextField
                                id="withdraw-reference"
                                label={t('Receiving account')}
                                value={withdrawForm.data.reference}
                                onChange={(e) => withdrawForm.setData('reference', e.target.value)}
                                error={withdrawForm.errors.reference}
                                hint={t('Bank, account name and number for the platform payout.')}
                            />
                        </div>
                        <div className="sm:col-span-2">
                            <TextField
                                id="withdraw-note"
                                label={t('Note')}
                                value={withdrawForm.data.note}
                                onChange={(e) => withdrawForm.setData('note', e.target.value)}
                                error={withdrawForm.errors.note}
                            />
                        </div>
                        <DialogFooter className="sm:col-span-2">
                            <Button type="button" variant="outline" onClick={closeWithdraw}>
                                {t('Cancel')}
                            </Button>
                            <Button disabled={withdrawForm.processing}>{t('Submit request')}</Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>
        </Page>
    );
}

function RequestStatus({ status }: { status: RequestRow['status'] }) {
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
