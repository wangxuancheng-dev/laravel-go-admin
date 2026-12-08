import { Link, useForm } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, type FormEvent } from 'react';

import { DataTable } from '@/components/data-table';
import { SelectField, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useFormatAmount } from '@/lib/amount';
import { useCurrencies } from '@/lib/currencies';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';
import {
    defaultWalletCurrency,
    parseWalletCurrencyKey,
    walletCurrencyKey,
    walletCurrencyOptions,
} from '@/lib/wallet-currency';

type Tenant = { id: number; code: string; name: string; status: string };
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
    status: string;
    created_at: string;
};

const columnHelper = createColumnHelper<Entry>();
const requestHelper = createColumnHelper<RequestRow>();

export default function TenantWallet({
    tenant,
    accounts = [],
    entries = [],
    deposits = [],
    withdrawals = [],
    serving = false,
}: {
    tenant: Tenant;
    accounts?: Account[];
    entries?: Entry[];
    deposits?: RequestRow[];
    withdrawals?: RequestRow[];
    serving?: boolean;
}) {
    const t = useT();
    const currencies = useCurrencies();
    const canManage = useCan()('wallet.manage');
    const formatDateTime = useFormatDateTime();
    const formatAmount = useFormatAmount();
    const initialCurrency = defaultWalletCurrency(accounts, currencies);
    const form = useForm({
        kind: 'credit',
        currency_key: walletCurrencyKey(initialCurrency),
        amount: '',
        reason: '',
    });
    form.transform((data) => {
        const choice = parseWalletCurrencyKey(data.currency_key);
        return {
            kind: data.kind,
            currency: choice.currency,
            scale: choice.scale,
            amount: Number(data.amount) || 0,
            reason: data.reason,
        };
    });

    const kindOptions = useMemo(
        () => [
            { value: 'credit', label: t('Credit') },
            { value: 'debit', label: t('Debit') },
        ],
        [t],
    );
    const currencyOptions = useMemo(() => walletCurrencyOptions(accounts, currencies), [accounts, currencies]);

    const columns = useMemo(
        () => [
            columnHelper.accessor('created_at', {
                header: t('Date'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            columnHelper.accessor('kind', {
                header: t('Type'),
                cell: (info) => (
                    <Badge variant={info.getValue() === 'credit' ? 'success' : 'secondary'}>
                        {info.getValue() === 'credit' ? t('Credit') : t('Debit')}
                    </Badge>
                ),
            }),
            columnHelper.display({
                id: 'amount',
                header: t('Amount'),
                cell: ({ row }) => (
                    <span className="tabular-nums">
                        {row.original.kind === 'credit' ? '+' : '−'}
                        {formatAmount(row.original.amount, row.original.scale, row.original.currency)}
                    </span>
                ),
            }),
            columnHelper.display({
                id: 'balance_after',
                header: t('Balance'),
                cell: ({ row }) => (
                    <span className="tabular-nums">
                        {formatAmount(row.original.balance_after, row.original.scale, row.original.currency)}
                    </span>
                ),
            }),
            columnHelper.accessor('note', { header: t('Note') }),
            columnHelper.accessor('ref', {
                header: t('Reference'),
                cell: (info) => <span className="font-mono text-xs">{info.getValue()}</span>,
            }),
        ],
        [t, formatAmount, formatDateTime],
    );

    function requestColumnsFor(kind: 'deposit' | 'withdrawal') {
        return [
            requestHelper.accessor('created_at', {
                header: t('Date'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            requestHelper.display({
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
            requestHelper.accessor('reference', {
                header: kind === 'deposit' ? t('Bank reference') : t('Receiving account'),
                cell: (info) => info.getValue() || '—',
            }),
            requestHelper.accessor('status', {
                header: t('Status'),
                cell: (info) => {
                    const value = info.getValue();
                    return (
                        <Badge
                            variant={value === 'approved' ? 'success' : value === 'pending' ? 'default' : 'secondary'}
                        >
                            {value === 'pending'
                                ? t('Pending review')
                                : value === 'approved'
                                  ? t('Approved')
                                  : value === 'rejected'
                                    ? t('Rejected')
                                    : t('Cancelled')}
                        </Badge>
                    );
                },
            }),
        ];
    }

    const depositColumns = useMemo(() => requestColumnsFor('deposit'), [formatAmount, formatDateTime, t]);
    const withdrawalColumns = useMemo(() => requestColumnsFor('withdrawal'), [formatAmount, formatDateTime, t]);

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!canManage || !serving) return;
        form.post(`/platform/tenants/${tenant.id}/wallet/adjustments`, {
            onSuccess: () => {
                form.setData('amount', '');
                form.setData('reason', '');
                form.clearErrors();
            },
        });
    }

    return (
        <Page
            title={t('Tenant wallet')}
            actions={
                <div className="flex flex-wrap gap-2">
                    <Button asChild variant="outline">
                        <Link href="/platform/wallet/deposits?status=pending">{t('Deposit requests')}</Link>
                    </Button>
                    <Button asChild variant="outline">
                        <Link href="/platform/wallet/withdrawals?status=pending">{t('Withdrawal requests')}</Link>
                    </Button>
                    <Button asChild variant="outline">
                        <Link href={`/platform/tenants/${tenant.id}`}>{t('Back to tenant')}</Link>
                    </Button>
                </div>
            }
        >
            <p className="mb-4 text-sm text-zinc-600 dark:text-zinc-400">
                {tenant.name}{' '}
                <span className="font-mono text-xs text-zinc-500 dark:text-zinc-400">({tenant.code})</span>
            </p>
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

                {canManage && serving ? (
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Adjust balance')}</CardTitle>
                        </CardHeader>
                        <CardContent>
                            <form className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3" onSubmit={submit}>
                                <SelectField
                                    id="kind"
                                    label={t('Type')}
                                    options={kindOptions}
                                    value={form.data.kind}
                                    onChange={(value) => form.setData('kind', value)}
                                    error={form.errors.kind}
                                />
                                <SelectField
                                    id="currency_key"
                                    label={t('Currency')}
                                    options={currencyOptions}
                                    value={form.data.currency_key}
                                    onChange={(value) => form.setData('currency_key', value)}
                                    error={
                                        form.errors.currency_key ||
                                        (form.errors as Record<string, string | undefined>).currency ||
                                        (form.errors as Record<string, string | undefined>).scale
                                    }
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
                                <div className="sm:col-span-2">
                                    <TextField
                                        id="reason"
                                        label={t('Reason')}
                                        value={form.data.reason}
                                        onChange={(e) => form.setData('reason', e.target.value)}
                                        error={form.errors.reason}
                                    />
                                </div>
                                <div className="flex items-end sm:col-span-2 lg:col-span-3">
                                    <Button type="submit" disabled={form.processing}>
                                        {t('Post adjustment')}
                                    </Button>
                                </div>
                            </form>
                        </CardContent>
                    </Card>
                ) : null}

                {!serving ? (
                    <p className="text-sm text-zinc-500">
                        {t('Tenant wallet is only available while the tenant is ready.')}
                    </p>
                ) : null}

                <div className="space-y-3">
                    <h2 className="text-sm font-medium text-zinc-700 dark:text-zinc-300">{t('Deposit requests')}</h2>
                    <DataTable columns={depositColumns} data={deposits} empty={t('No deposit requests yet.')} />
                </div>

                <div className="space-y-3">
                    <h2 className="text-sm font-medium text-zinc-700 dark:text-zinc-300">{t('Withdrawal requests')}</h2>
                    <DataTable
                        columns={withdrawalColumns}
                        data={withdrawals}
                        empty={t('No withdrawal requests yet.')}
                    />
                </div>

                <div className="space-y-3">
                    <h2 className="text-sm font-medium text-zinc-700 dark:text-zinc-300">{t('Ledger')}</h2>
                    <DataTable columns={columns} data={entries} empty={t('No ledger entries yet.')} />
                </div>
            </div>
        </Page>
    );
}
