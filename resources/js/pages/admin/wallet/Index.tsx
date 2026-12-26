import { router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useState } from 'react';

import { DataTable } from '@/components/data-table';
import { Page } from '@/components/page';
import { SensitiveValue } from '@/components/sensitive-value';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { useFormatAmount } from '@/lib/amount';
import { useCurrencies } from '@/lib/currencies';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import { walletCurrencyOptions } from '@/lib/wallet-currency';
import { AmountLimits, PayoutAccounts, type AmountLimit, type Bank, type PayoutAccount } from './Settings';
import { TopUpDialog } from './TopUpDialog';
import type { Account } from './transfer';
import { WithdrawDialog } from './WithdrawDialog';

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

const reopen = (s: { key: number }) => ({ open: true, key: s.key + 1 });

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
    pay_url,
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
    pay_url: string;
    can_request_deposit?: boolean;
    can_withdraw?: boolean;
}) {
    const t = useT();
    const currencies = useCurrencies();
    const base = useBase();
    const { busy, confirmThen } = useVisitLock();
    const formatDateTime = useFormatDateTime();
    const formatAmount = useFormatAmount();
    const canViewMedia = useCan()('media.view');
    const canTopUp = can_top_up || can_request_deposit;
    const [topUp, setTopUp] = useState({ open: false, key: 0 });
    const [withdraw, setWithdraw] = useState({ open: false, key: 0 });

    const currencyOptions = useMemo(
        () => walletCurrencyOptions([...accounts, ...limits], currencies),
        [accounts, limits, currencies],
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
                    (r.bank_code ? (
                        <>
                            {r.bank_code} · {r.account_name} ·{' '}
                            <SensitiveValue type="withdrawal" id={r.id} field="account_no" value={r.account_no ?? ''} />
                        </>
                    ) : (
                        r.reference && (
                            <SensitiveValue type="withdrawal" id={r.id} field="reference" value={r.reference} />
                        )
                    )) ||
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
                                              {
                                                  title:
                                                      kind === 'deposit'
                                                          ? t('Cancel deposit request?')
                                                          : t('Cancel withdrawal request?'),
                                                  confirmLabel: t('Cancel request'),
                                              },
                                              (opts) =>
                                                  router.delete(
                                                      `/admin/wallet/${kind === 'deposit' ? 'deposits' : 'withdrawals'}/${row.original.id}`,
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
                        <Button type="button" variant="outline" onClick={() => setWithdraw(reopen)}>
                            {t('Withdraw')}
                        </Button>
                    ) : null}
                    {canTopUp ? (
                        <Button type="button" onClick={() => setTopUp(reopen)}>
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

            {canTopUp ? (
                <TopUpDialog
                    key={`top-up-${topUp.key}`}
                    open={topUp.open}
                    onClose={() => setTopUp((s) => ({ ...s, open: false }))}
                    accounts={accounts}
                    limits={limits}
                    currencyOptions={currencyOptions}
                    privateProof={private_proof}
                    canTopUp={can_top_up}
                    payURL={pay_url}
                    canRequestDeposit={can_request_deposit}
                />
            ) : null}
            {can_withdraw ? (
                <WithdrawDialog
                    key={`withdraw-${withdraw.key}`}
                    open={withdraw.open}
                    onClose={() => setWithdraw((s) => ({ ...s, open: false }))}
                    accounts={accounts}
                    limits={limits}
                    payoutAccounts={payout_accounts}
                    privateProof={private_proof}
                />
            ) : null}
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
