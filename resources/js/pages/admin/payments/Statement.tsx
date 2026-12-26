import { router, useForm } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, type FormEvent } from 'react';

import { DataTable } from '@/components/data-table';
import { DateField, SelectField, SwitchField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { PaymentsNav } from '@/components/payments-nav';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useFormatAmount } from '@/lib/amount';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';

type MatchRow = {
    match: string;
    kind: string;
    provider_ref: string;
    merchant_sn: string;
    status: string;
    amount: number;
    fee: number;
    currency: string;
    local_id: number | null;
    local_amount: number | null;
    local_status: string;
};

type Result = {
    provider: string;
    items: MatchRow[];
    counts: Record<string, number>;
};

const columnHelper = createColumnHelper<MatchRow>();

function matchVariant(match: string) {
    if (match === 'matched') return 'success' as const;
    if (match === 'unmatched_statement' || match === 'unmatched_local') return 'outline' as const;
    return 'secondary' as const;
}

export default function PaymentsStatement({
    providers = [],
    provider = '',
    day = '',
    daily = false,
    result,
    scale = 100,
}: {
    providers?: string[];
    provider?: string;
    day?: string;
    daily?: boolean;
    result?: Result;
    scale?: number;
}) {
    const t = useT();
    const base = useBase();
    const can = useCan();
    const formatAmount = useFormatAmount();
    const form = useForm({ provider, day });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post(`${base}/payments/statements`);
    }

    const providerOptions = useMemo(() => providers.map((value) => ({ value, label: value })), [providers]);

    const columns = useMemo(
        () => [
            columnHelper.accessor('match', {
                header: t('Match'),
                cell: (info) => <Badge variant={matchVariant(info.getValue())}>{t(info.getValue())}</Badge>,
            }),
            columnHelper.accessor('kind', {
                header: t('Kind'),
                cell: (info) => t(info.getValue()),
            }),
            columnHelper.accessor('merchant_sn', {
                header: t('Merchant order'),
                cell: (info) => <span className="font-mono text-xs break-all">{info.getValue() || '—'}</span>,
            }),
            columnHelper.accessor('provider_ref', {
                header: t('Channel ref'),
                cell: (info) => <span className="font-mono text-xs break-all">{info.getValue() || '—'}</span>,
            }),
            columnHelper.display({
                id: 'amount',
                header: t('Amount'),
                cell: ({ row }) => (
                    <span className="tabular-nums">
                        {formatAmount(row.original.amount, scale, row.original.currency)}
                    </span>
                ),
            }),
            columnHelper.accessor('status', {
                header: t('Channel status'),
                cell: (info) => t(info.getValue()),
            }),
            columnHelper.display({
                id: 'local',
                header: t('Local'),
                cell: ({ row }) => {
                    const { local_id, local_amount, local_status, currency } = row.original;
                    if (local_id == null) return '—';
                    return (
                        <span className="text-sm">
                            #{local_id}
                            {local_amount != null ? ` · ${formatAmount(local_amount, scale, currency)}` : ''}
                            {local_status ? ` · ${t(local_status)}` : ''}
                        </span>
                    );
                },
            }),
        ],
        // eslint-disable-next-line react-hooks/exhaustive-deps
        [formatAmount, scale, t],
    );

    const counts = result?.counts ?? {};

    return (
        <Page title={t('Statements')}>
            <PaymentsNav active="statements" />
            <div className="space-y-6">
                <form className="flex flex-wrap items-start gap-3" autoComplete="off" onSubmit={submit}>
                    <div className="w-48">
                        <SelectField
                            id="provider"
                            label={t('Provider')}
                            value={form.data.provider}
                            onChange={(value) => form.setData('provider', value)}
                            options={providerOptions}
                            error={form.errors.provider}
                        />
                    </div>
                    <div className="w-48">
                        <DateField
                            id="day"
                            label={t('Day')}
                            value={form.data.day}
                            onChange={(value) => form.setData('day', value)}
                            error={form.errors.day}
                        />
                    </div>
                    <div className="pt-6">
                        <Button disabled={form.processing || !providers.length}>{t('Match statement')}</Button>
                    </div>
                </form>

                <div className="max-w-xl">
                    <SwitchField
                        id="daily_statements"
                        label={t('Match every day')}
                        description={t(
                            "Checks yesterday's statements at 12:00 Beijing time and alerts whoever manages payments when something differs.",
                        )}
                        disabled={!can('payments.manage')}
                        checked={daily}
                        onCheckedChange={(enabled) =>
                            router.put(`${base}/payments/statements/daily`, { enabled }, { preserveScroll: true })
                        }
                    />
                </div>

                {!providers.length ? (
                    <p className="text-sm text-zinc-600 dark:text-zinc-400">
                        {t('No channel with statement download is configured.')}
                    </p>
                ) : null}

                {result ? (
                    <div className="space-y-4">
                        <div className="flex flex-wrap gap-3 text-sm text-zinc-600 dark:text-zinc-400">
                            {(
                                [
                                    'matched',
                                    'amount_mismatch',
                                    'status_mismatch',
                                    'unmatched_statement',
                                    'unmatched_local',
                                ] as const
                            ).map((key) =>
                                counts[key] ? (
                                    <span key={key}>
                                        {t(key)}: {counts[key]}
                                    </span>
                                ) : null,
                            )}
                        </div>
                        <DataTable columns={columns} data={result.items} empty={t('No statement rows for that day.')} />
                    </div>
                ) : null}
            </div>
        </Page>
    );
}
