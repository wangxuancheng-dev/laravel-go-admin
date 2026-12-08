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
import { useCurrencies } from '@/lib/currencies';
import { useFormatDateTime, useLocale, useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import type { Currency } from '@/lib/currencies';
import {
    defaultWalletCurrency,
    isCryptoCurrency,
    parseWalletCurrencyKey,
    walletAccountOptions,
    walletCurrencyKey,
    walletCurrencyOptions,
} from '@/lib/wallet-currency';
import { ProofField } from './ProofField';
import { AmountLimits, PayoutAccounts, type AmountLimit, type Bank, type PayoutAccount } from './Settings';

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
    proof_media_id: number | null;
    tx_hash?: string;
    address?: string;
    bank_code?: string;
    account_name?: string;
    account_no?: string;
    status: 'pending' | 'approved' | 'rejected' | 'cancelled';
    requester: string;
    review_note: string;
    reviewed_by: string;
    created_at: string;
};

const entryColumns = createColumnHelper<Entry>();
const requestColumns = createColumnHelper<RequestRow>();

function emptyTransferForm(accounts: Account[] = [], currencies: Currency[] = [], accountsOnly = false) {
    const choice = accountsOnly
        ? defaultWalletCurrency(accounts, currencies)
        : defaultWalletCurrency(accounts.length ? accounts : [], currencies);
    return {
        currency_key: walletCurrencyKey(choice),
        amount: '',
        note: '',
        reference: '',
        tx_hash: '',
        address: '',
        proof_media_id: null as number | null,
        payout_account_id: '',
    };
}

export default function WalletIndex({
    accounts = [],
    entries = [],
    deposits = [],
    withdrawals = [],
    payout_accounts = [],
    limits = [],
    banks = [],
    private_proof = false,
    can_top_up = false,
    can_request_deposit = false,
    can_withdraw = false,
}: {
    accounts?: Account[];
    entries?: Entry[];
    deposits?: RequestRow[];
    withdrawals?: RequestRow[];
    payout_accounts?: PayoutAccount[];
    limits?: AmountLimit[];
    banks?: Bank[];
    private_proof?: boolean;
    can_top_up?: boolean;
    can_request_deposit?: boolean;
    can_withdraw?: boolean;
}) {
    const t = useT();
    const currencies = useCurrencies();
    const base = useBase();
    const confirm = useConfirm();
    const { busy, confirmThen } = useVisitLock();
    const formatDateTime = useFormatDateTime();
    const formatFiat = useFormatAmount();
    const locale = useLocale();
    const formatAmount = (amount: number, scale: number, currency: string) =>
        isCryptoCurrency(currency)
            ? `${(amount / scale).toLocaleString(locale === 'zh' ? 'zh-CN' : 'en-US', { maximumFractionDigits: 6 })} ${currency}`
            : formatFiat(amount, scale, currency);
    const canViewMedia = useCan()('media.view');
    const canTopUp = can_top_up || can_request_deposit;
    const [topUpOpen, setTopUpOpen] = useState(false);
    const [withdrawOpen, setWithdrawOpen] = useState(false);
    const [uploading, setUploading] = useState(false);
    const [topUpMode, setTopUpMode] = useState<'online' | 'review'>(can_request_deposit ? 'review' : 'online');

    const depositForm = useForm(emptyTransferForm(accounts, currencies));
    depositForm.transform((data) => {
        const choice = parseWalletCurrencyKey(data.currency_key);
        return {
            currency: choice.currency,
            scale: choice.scale,
            amount: Number(data.amount) || 0,
            note: data.note,
            reference: isCryptoCurrency(choice.currency) ? '' : data.reference,
            tx_hash: isCryptoCurrency(choice.currency) ? data.tx_hash : '',
            proof_media_id: data.proof_media_id,
        };
    });

    const withdrawForm = useForm(emptyTransferForm(accounts, currencies, true));
    withdrawForm.transform((data) => {
        const choice = parseWalletCurrencyKey(data.currency_key);
        return {
            currency: choice.currency,
            scale: choice.scale,
            amount: Number(data.amount) || 0,
            note: data.note,
            reference: isCryptoCurrency(choice.currency) || data.payout_account_id ? '' : data.reference,
            address: isCryptoCurrency(choice.currency) ? data.address : '',
            payout_account_id:
                !isCryptoCurrency(choice.currency) && data.payout_account_id ? Number(data.payout_account_id) : null,
            proof_media_id: data.proof_media_id,
        };
    });

    const currencyOptions = useMemo(
        () => walletCurrencyOptions([...accounts, ...limits], currencies),
        [accounts, limits, currencies],
    );
    const depositCrypto = isCryptoCurrency(parseWalletCurrencyKey(depositForm.data.currency_key).currency);
    const withdrawCurrency = parseWalletCurrencyKey(withdrawForm.data.currency_key).currency;
    const withdrawCrypto = isCryptoCurrency(withdrawCurrency);
    const savedAccounts = payout_accounts.filter((a) => a.currency === withdrawCurrency);
    function defaultPayout(key: string) {
        return (
            payout_accounts
                .find((a) => a.currency === parseWalletCurrencyKey(key).currency && a.is_default)
                ?.id.toString() ?? ''
        );
    }
    function amountHint(key: string, kind: 'deposit' | 'withdrawal') {
        const row = limits.find((l) => walletCurrencyKey(l) === key);
        if (!row) return undefined;
        const min = row[`${kind}_min`],
            max = row[`${kind}_max`];
        return [
            min ? t('Minimum: {amount}', { amount: `${min} ${row.currency}` }) : '',
            max ? t('Maximum: {amount}', { amount: `${max} ${row.currency}` }) : '',
        ]
            .filter(Boolean)
            .join(' · ');
    }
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
            requestColumns.display({
                id: 'details',
                header: t('Reference'),
                cell: ({ row: { original: r } }) =>
                    r.tx_hash ||
                    r.address ||
                    (r.bank_code ? [r.bank_code, r.account_name, r.account_no].join(' · ') : r.reference) ||
                    '—',
            }),
            requestColumns.accessor('proof_media_id', {
                header: t('Proof file'),
                cell: (info) =>
                    info.getValue() ? (
                        canViewMedia ? (
                            <a
                                className="underline"
                                target="_blank"
                                rel="noreferrer"
                                href={`${base}/media/${info.getValue()}/file`}
                            >
                                #{info.getValue()}
                            </a>
                        ) : (
                            `#${info.getValue()}`
                        )
                    ) : (
                        '—'
                    ),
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
        if (uploading) return;
        setTopUpOpen(false);
        depositForm.setData(emptyTransferForm(accounts, currencies));
        depositForm.clearErrors();
        setTopUpMode(can_request_deposit ? 'review' : 'online');
    }

    function closeWithdraw() {
        if (uploading) return;
        setWithdrawOpen(false);
        withdrawForm.setData(emptyTransferForm(accounts, currencies, true));
        withdrawForm.clearErrors();
    }

    function submitDeposit(event: FormEvent) {
        event.preventDefault();
        if (uploading) return;
        depositForm.post('/wallet/deposits', { onSuccess: () => closeTopUp() });
    }

    function submitWithdraw(event: FormEvent) {
        event.preventDefault();
        if (uploading) return;
        withdrawForm.post('/wallet/withdrawals', { onSuccess: () => closeWithdraw() });
    }

    function openTopUp() {
        setTopUpMode(can_request_deposit ? 'review' : 'online');
        depositForm.setData(emptyTransferForm(accounts, currencies));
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
                        <Button
                            type="button"
                            variant="outline"
                            onClick={() => {
                                const data = emptyTransferForm(accounts, currencies, true);
                                withdrawForm.setData({ ...data, payout_account_id: defaultPayout(data.currency_key) });
                                setWithdrawOpen(true);
                            }}
                        >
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
                    <TabsList className="h-auto flex-wrap">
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
                        {can_request_deposit && <TabsTrigger value="payouts">{t('Payout accounts')}</TabsTrigger>}
                        {can_request_deposit && <TabsTrigger value="limits">{t('Amount limits')}</TabsTrigger>}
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
                    {can_request_deposit && (
                        <TabsContent value="payouts">
                            <PayoutAccounts accounts={payout_accounts} banks={banks} currencies={currencyOptions} />
                        </TabsContent>
                    )}
                    {can_request_deposit && (
                        <TabsContent value="limits">
                            <AmountLimits limits={limits} currencies={currencyOptions} />
                        </TabsContent>
                    )}
                </Tabs>
            </div>

            <Dialog open={topUpOpen} onOpenChange={(next) => !next && closeTopUp()}>
                <DialogContent className="max-h-[90vh] max-w-lg overflow-y-auto">
                    <DialogTitle>{t('Top up')}</DialogTitle>
                    <div className="mt-4 space-y-4">
                        {topUpModeOptions.length > 1 ? (
                            <SelectField
                                id="top-up-mode"
                                label={t('Method')}
                                options={topUpModeOptions}
                                value={topUpMode}
                                disabled={uploading}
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
                                    hint={amountHint(depositForm.data.currency_key, 'deposit')}
                                />
                                {depositCrypto ? (
                                    <TextField
                                        id="deposit-tx"
                                        label={t('Transaction hash')}
                                        required
                                        value={depositForm.data.tx_hash}
                                        error={depositForm.errors.tx_hash}
                                        onChange={(e) => depositForm.setData('tx_hash', e.target.value)}
                                    />
                                ) : (
                                    <TextField
                                        id="deposit-reference"
                                        label={t('Bank reference')}
                                        value={depositForm.data.reference}
                                        onChange={(e) => depositForm.setData('reference', e.target.value)}
                                        error={depositForm.errors.reference}
                                    />
                                )}
                                <ProofField
                                    kind="deposit"
                                    privateUpload={private_proof}
                                    value={depositForm.data.proof_media_id}
                                    onChange={(id) => depositForm.setData('proof_media_id', id)}
                                    busy={uploading}
                                    onBusy={setUploading}
                                    error={depositForm.errors.proof_media_id}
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
                                    <Button disabled={uploading || depositForm.processing}>
                                        {t('Submit request')}
                                    </Button>
                                </DialogFooter>
                            </form>
                        ) : null}
                    </div>
                </DialogContent>
            </Dialog>

            <Dialog open={withdrawOpen} onOpenChange={(next) => !next && closeWithdraw()}>
                <DialogContent className="max-h-[90vh] max-w-lg overflow-y-auto">
                    <DialogTitle>{t('Withdraw')}</DialogTitle>
                    <form className="mt-4 grid gap-3 sm:grid-cols-2" autoComplete="off" onSubmit={submitWithdraw}>
                        <SelectField
                            id="withdraw-currency"
                            label={t('Currency')}
                            options={accountOptions}
                            value={withdrawForm.data.currency_key}
                            onChange={(value) =>
                                withdrawForm.setData({
                                    ...withdrawForm.data,
                                    currency_key: value,
                                    payout_account_id: defaultPayout(value),
                                    reference: '',
                                    address: '',
                                })
                            }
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
                            hint={amountHint(withdrawForm.data.currency_key, 'withdrawal')}
                        />
                        <div className="sm:col-span-2">
                            {withdrawCrypto ? (
                                <TextField
                                    id="withdraw-address"
                                    label={t('Withdrawal address')}
                                    required
                                    value={withdrawForm.data.address}
                                    error={withdrawForm.errors.address}
                                    onChange={(e) => withdrawForm.setData('address', e.target.value)}
                                />
                            ) : (
                                <div className="space-y-3">
                                    {savedAccounts.length > 0 && (
                                        <SelectField
                                            id="withdraw-payout"
                                            label={t('Payout account')}
                                            allowEmpty
                                            emptyLabel={t('Enter account manually')}
                                            value={withdrawForm.data.payout_account_id}
                                            error={withdrawForm.errors.payout_account_id}
                                            options={savedAccounts.map((a) => ({
                                                value: String(a.id),
                                                label: `${a.label} · ${a.bank_name} · ${a.account_no}`,
                                            }))}
                                            onChange={(v) => withdrawForm.setData('payout_account_id', v)}
                                        />
                                    )}
                                    {!withdrawForm.data.payout_account_id && (
                                        <TextField
                                            id="withdraw-reference"
                                            label={t('Receiving account')}
                                            value={withdrawForm.data.reference}
                                            onChange={(e) => withdrawForm.setData('reference', e.target.value)}
                                            error={withdrawForm.errors.reference}
                                            hint={t('Bank, account name and number for the platform payout.')}
                                        />
                                    )}
                                </div>
                            )}
                        </div>
                        <ProofField
                            kind="withdrawal"
                            privateUpload={private_proof}
                            value={withdrawForm.data.proof_media_id}
                            onChange={(id) => withdrawForm.setData('proof_media_id', id)}
                            busy={uploading}
                            onBusy={setUploading}
                            error={withdrawForm.errors.proof_media_id}
                        />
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
                            <Button disabled={uploading || withdrawForm.processing}>{t('Submit request')}</Button>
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
