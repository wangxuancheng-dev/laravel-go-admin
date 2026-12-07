import { Head, usePage } from '@inertiajs/react';
import { useMemo, useState, type FormEvent } from 'react';

import { LocaleSwitcher } from '@/components/locale-switcher';
import { SelectField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { RequestError, requestJSON } from '@/lib/http';
import { useT } from '@/lib/i18n';
import { amountRange } from '@/lib/payment-amount';
import { cn } from '@/lib/utils';
import type { SharedProps } from '@/types';

type Method = {
    source: string;
    source_id: number;
    name: string;
    direction: string;
    currency: string;
    min_amount: number;
    max_amount: number;
    provider: string;
    requires_bank?: boolean;
};

type Bank = {
    code: string;
    name: string;
    currency: string;
};

type CollectResult = {
    kind: string;
    url?: string;
    qrcode?: string;
    params?: Record<string, string>;
};

function methodKey(method: Method) {
    return `${method.source}:${method.source_id}`;
}

function parseMethodKey(key: string): { source: string; source_id: number } | null {
    const i = key.indexOf(':');
    if (i < 0) return null;
    const source_id = Number(key.slice(i + 1));
    if (!Number.isFinite(source_id)) return null;
    return { source: key.slice(0, i), source_id };
}

function isImageSrc(value: string) {
    return /^(https?:|data:image\/)/i.test(value);
}

function formatAmountLabel(amount: string, currency?: string) {
    const n = Number(amount);
    if (!amount.trim() || !Number.isFinite(n) || n <= 0) return null;
    const value = Number.isInteger(n) ? String(n) : n.toFixed(2).replace(/\.?0+$/, '');
    return currency ? `${value} ${currency}` : value;
}

export default function Pay({ methods, banks }: { methods: Method[]; banks: Bank[] }) {
    const { props } = usePage<SharedProps>();
    const t = useT();
    const collectMethods = useMemo(() => methods.filter((m) => m.direction !== 'payout'), [methods]);

    return (
        <>
            <Head title={t('Pay')} />
            <div className="min-h-screen bg-white text-zinc-900 dark:bg-zinc-950 dark:text-zinc-50">
                <header className="border-b border-zinc-200 dark:border-zinc-800">
                    <div className="mx-auto flex max-w-xl items-center justify-between gap-4 px-4 py-4 sm:px-6">
                        <div className="flex min-w-0 items-center gap-3">
                            {props.logo_url ? (
                                <img
                                    src={props.logo_url}
                                    alt=""
                                    className="h-9 w-9 shrink-0 rounded-md object-contain"
                                />
                            ) : null}
                            <div className="min-w-0">
                                <p className="truncate text-sm font-semibold tracking-tight">
                                    {props.name || t('Pay')}
                                </p>
                                <p className="text-xs text-zinc-500 dark:text-zinc-400">{t('Secure checkout')}</p>
                            </div>
                        </div>
                        <LocaleSwitcher />
                    </div>
                </header>

                <main className="mx-auto max-w-xl px-4 py-8 sm:px-6 sm:py-12">
                    <CollectForm methods={collectMethods} banks={banks} />
                </main>
            </div>
        </>
    );
}

function CollectForm({ methods, banks }: { methods: Method[]; banks: Bank[] }) {
    const t = useT();
    const [methodKeyValue, setMethodKeyValue] = useState(methods[0] ? methodKey(methods[0]) : '');
    const [amount, setAmount] = useState('');
    const [bankCode, setBankCode] = useState('');
    const [userId, setUserId] = useState('');
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [result, setResult] = useState<CollectResult | null>(null);

    const selected = methods.find((m) => methodKey(m) === methodKeyValue);
    const needsBank = Boolean(selected?.requires_bank);
    const range = selected ? amountRange(selected) : '';
    const payLabel = formatAmountLabel(amount, selected?.currency);
    const bankOptions = useMemo(() => {
        if (!selected) return [];
        return banks
            .filter((b) => !b.currency || b.currency === selected.currency)
            .map((b) => ({
                value: b.code,
                label: b.currency ? `${b.name} (${b.currency})` : b.name,
            }));
    }, [banks, selected]);

    async function submit(event: FormEvent) {
        event.preventDefault();
        setError(null);
        setResult(null);
        const parsed = parseMethodKey(methodKeyValue);
        if (!parsed) return;
        if (needsBank && !bankCode.trim()) {
            setError(t('Select the bank for deposit.'));
            return;
        }
        setBusy(true);
        try {
            const body = await requestJSON<CollectResult>('/api/public/v1/payments/collect', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    source: parsed.source,
                    source_id: parsed.source_id,
                    amount: Number(amount),
                    user_id: userId,
                    unified_bank_code: bankCode.trim(),
                }),
            });
            if (!body) {
                setError(t('Something went wrong on our side.'));
                return;
            }
            setResult(body);
            if (body.kind === 'redirect' && body.url) {
                window.location.assign(body.url);
            }
        } catch (err) {
            setError(err instanceof RequestError ? err.message : t('Something went wrong on our side.'));
        } finally {
            setBusy(false);
        }
    }

    if (methods.length === 0) {
        return (
            <div className="rounded-xl border border-dashed border-zinc-300 px-6 py-16 text-center dark:border-zinc-700">
                <p className="text-sm text-zinc-500 dark:text-zinc-400">{t('No collect methods.')}</p>
            </div>
        );
    }

    if (result?.kind === 'qrcode' || (result?.params && Object.keys(result.params).length > 0)) {
        return (
            <div className="space-y-6">
                <CheckoutResult result={result} amountLabel={payLabel} methodName={selected?.name} />
                <Button type="button" variant="ghost" className="w-full" onClick={() => setResult(null)}>
                    {t('Pay another amount')}
                </Button>
            </div>
        );
    }

    return (
        <form className="space-y-8" autoComplete="off" onSubmit={submit}>
            <section className="space-y-3">
                <label htmlFor="collect-amount" className="block text-sm font-medium text-zinc-600 dark:text-zinc-300">
                    {t('Amount')}
                </label>
                <div className="flex items-end gap-3 border-b border-zinc-300 pb-2 focus-within:border-zinc-900 dark:border-zinc-700 dark:focus-within:border-zinc-200">
                    <input
                        id="collect-amount"
                        type="number"
                        min={selected?.min_amount || 1}
                        max={selected?.max_amount || undefined}
                        required
                        autoComplete="off"
                        autoFocus
                        inputMode="decimal"
                        value={amount}
                        onChange={(e) => setAmount(e.target.value)}
                        placeholder="0"
                        className="w-full border-0 bg-transparent text-4xl font-semibold tracking-tight outline-none placeholder:text-zinc-300 dark:placeholder:text-zinc-700 sm:text-5xl"
                    />
                    <span className="shrink-0 pb-1 text-sm font-medium text-zinc-500 dark:text-zinc-400">
                        {selected?.currency || ''}
                    </span>
                </div>
                {range ? (
                    <p className="text-xs text-zinc-500 dark:text-zinc-400">
                        {t('Allowed amount: {range} {currency}', { range, currency: selected?.currency || '' })}
                    </p>
                ) : null}
            </section>

            <section className="space-y-3">
                <h2 className="text-sm font-medium text-zinc-600 dark:text-zinc-300">{t('Payment method')}</h2>
                <div className="divide-y divide-zinc-200 overflow-hidden rounded-xl border border-zinc-200 dark:divide-zinc-800 dark:border-zinc-800">
                    {methods.map((method) => {
                        const key = methodKey(method);
                        const active = key === methodKeyValue;
                        return (
                            <label
                                key={key}
                                className={cn(
                                    'flex cursor-pointer items-center gap-3 px-4 py-3.5 transition-colors',
                                    active
                                        ? 'bg-zinc-50 dark:bg-zinc-900'
                                        : 'hover:bg-zinc-50/70 dark:hover:bg-zinc-900/50',
                                )}
                            >
                                <input
                                    type="radio"
                                    name="pay-method"
                                    className="size-4 shrink-0 accent-zinc-900 dark:accent-zinc-100"
                                    checked={active}
                                    onChange={() => {
                                        setMethodKeyValue(key);
                                        setBankCode('');
                                        setResult(null);
                                    }}
                                />
                                <span className="min-w-0 flex-1 truncate font-medium">{method.name}</span>
                                <span className="shrink-0 text-xs font-medium uppercase tracking-wide text-zinc-500 dark:text-zinc-400">
                                    {method.currency}
                                </span>
                            </label>
                        );
                    })}
                </div>
            </section>

            {(needsBank || bankOptions.length > 0) && (
                <SelectField
                    id="collect-bank"
                    label={t('Bank')}
                    value={bankCode}
                    onChange={setBankCode}
                    options={bankOptions}
                    allowEmpty={!needsBank}
                    emptyLabel={t('None')}
                    hint={needsBank ? t('Select the bank for deposit.') : undefined}
                />
            )}

            <TextField
                id="collect-user-id"
                label={t('Order / user ID')}
                name="pay-user-id"
                autoComplete="off"
                value={userId}
                onChange={(e) => setUserId(e.target.value)}
            />

            {error ? <p className="text-sm text-red-600 dark:text-red-400">{error}</p> : null}

            {result?.kind === 'redirect' && result.url ? <CheckoutResult result={result} /> : null}

            <Button className="h-12 w-full text-base" disabled={busy || !selected || !payLabel}>
                {busy ? t('Processing...') : payLabel ? t('Pay {amount}', { amount: payLabel }) : t('Pay')}
            </Button>
        </form>
    );
}

function CheckoutResult({
    result,
    amountLabel,
    methodName,
}: {
    result: CollectResult;
    amountLabel?: string | null;
    methodName?: string;
}) {
    const t = useT();

    if (result.kind === 'redirect' && result.url) {
        return (
            <div className="space-y-3 rounded-xl border border-zinc-200 bg-zinc-50 p-4 text-sm dark:border-zinc-800 dark:bg-zinc-900">
                <p className="font-medium">{t('Continue in the payment window')}</p>
                <Button asChild className="w-full" variant="outline">
                    <a href={result.url}>{t('Open payment page')}</a>
                </Button>
            </div>
        );
    }

    if (result.kind === 'qrcode' && result.qrcode) {
        return (
            <div className="space-y-5 rounded-xl border border-zinc-200 px-6 py-8 text-center dark:border-zinc-800">
                {amountLabel ? <p className="text-3xl font-semibold tracking-tight">{amountLabel}</p> : null}
                {methodName ? <p className="text-sm text-zinc-500 dark:text-zinc-400">{methodName}</p> : null}
                <p className="text-sm font-medium">{t('Scan to pay')}</p>
                {isImageSrc(result.qrcode) ? (
                    <img
                        src={result.qrcode}
                        alt=""
                        className="mx-auto h-52 w-52 rounded-lg bg-white object-contain p-3 shadow-sm"
                    />
                ) : (
                    <p className="break-all font-mono text-xs text-zinc-600 dark:text-zinc-300">{result.qrcode}</p>
                )}
            </div>
        );
    }

    if (result.params && Object.keys(result.params).length > 0) {
        return (
            <div className="space-y-4 rounded-xl border border-zinc-200 p-5 text-sm dark:border-zinc-800">
                {amountLabel ? <p className="text-2xl font-semibold tracking-tight">{amountLabel}</p> : null}
                <p className="font-medium">{t('Checkout result')}</p>
                <dl className="space-y-3">
                    {Object.entries(result.params).map(([key, value]) => (
                        <div key={key} className="grid gap-1 sm:grid-cols-[7rem_1fr]">
                            <dt className="text-zinc-500 dark:text-zinc-400">{key}</dt>
                            <dd className="break-all font-mono text-xs">{value}</dd>
                        </div>
                    ))}
                </dl>
            </div>
        );
    }

    return null;
}
