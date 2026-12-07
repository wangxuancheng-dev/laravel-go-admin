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

function formatAmountValue(amount: string) {
    const n = Number(amount);
    if (!amount.trim() || !Number.isFinite(n) || n <= 0) return null;
    return Number.isInteger(n) ? String(n) : n.toFixed(2).replace(/\.?0+$/, '');
}

function LockIcon({ className }: { className?: string }) {
    return (
        <svg viewBox="0 0 16 16" fill="none" aria-hidden className={className}>
            <path
                d="M5.5 6.5V5a2.5 2.5 0 0 1 5 0v1.5M4 6.5h8v7H4v-7Z"
                stroke="currentColor"
                strokeWidth="1.25"
                strokeLinejoin="round"
            />
        </svg>
    );
}

export default function Pay({ methods, banks }: { methods: Method[]; banks: Bank[] }) {
    const { props } = usePage<SharedProps>();
    const t = useT();
    const collectMethods = useMemo(() => methods.filter((m) => m.direction !== 'payout'), [methods]);

    return (
        <>
            <Head title={t('Pay')} />
            <div className="min-h-screen bg-white text-zinc-900 dark:bg-zinc-950 dark:text-zinc-50">
                <div className="absolute top-3 right-3 z-10 sm:top-4 sm:right-5">
                    <LocaleSwitcher />
                </div>
                <CollectCheckout
                    merchant={props.name || t('Pay')}
                    logoUrl={props.logo_url}
                    methods={collectMethods}
                    banks={banks}
                />
            </div>
        </>
    );
}

function CollectCheckout({
    merchant,
    logoUrl,
    methods,
    banks,
}: {
    merchant: string;
    logoUrl?: string | null;
    methods: Method[];
    banks: Bank[];
}) {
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
    const amountValue = formatAmountValue(amount);
    const payLabel = amountValue && selected ? `${amountValue} ${selected.currency}` : null;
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
            <div className="flex min-h-screen items-center justify-center px-6">
                <p className="text-sm text-zinc-500 dark:text-zinc-400">{t('No collect methods.')}</p>
            </div>
        );
    }

    const showingResult =
        result && (result.kind === 'qrcode' || (result.params && Object.keys(result.params).length > 0));

    return (
        <div className="mx-auto grid min-h-screen max-w-6xl lg:grid-cols-[minmax(0,0.95fr)_minmax(0,1.05fr)]">
            <aside className="relative flex flex-col justify-between border-b border-zinc-200 bg-zinc-50 px-6 py-8 sm:px-10 sm:py-10 lg:border-r lg:border-b-0 dark:border-zinc-800 dark:bg-zinc-900/60">
                <div className="space-y-10">
                    <div className="flex items-center gap-3">
                        {logoUrl ? (
                            <img src={logoUrl} alt="" className="h-8 w-8 rounded-md object-contain" />
                        ) : (
                            <div className="flex h-8 w-8 items-center justify-center rounded-md bg-zinc-900 text-xs font-semibold text-white dark:bg-zinc-100 dark:text-zinc-900">
                                {merchant.slice(0, 1).toUpperCase()}
                            </div>
                        )}
                        <p className="truncate text-sm font-medium tracking-tight">{merchant}</p>
                    </div>

                    <div className="space-y-2">
                        <p className="text-sm text-zinc-500 dark:text-zinc-400">{t('Pay')}</p>
                        <p className="font-serif text-4xl tracking-tight tabular-nums sm:text-5xl">
                            {payLabel ?? (
                                <span className="text-zinc-300 dark:text-zinc-600">0 {selected?.currency || ''}</span>
                            )}
                        </p>
                    </div>

                    <dl className="space-y-4 text-sm">
                        <div className="flex items-start justify-between gap-6">
                            <dt className="text-zinc-500 dark:text-zinc-400">{t('Payment method')}</dt>
                            <dd className="max-w-[60%] text-right font-medium">{selected?.name}</dd>
                        </div>
                        {userId.trim() ? (
                            <div className="flex items-start justify-between gap-6">
                                <dt className="text-zinc-500 dark:text-zinc-400">{t('Order / user ID')}</dt>
                                <dd className="max-w-[60%] break-all text-right font-medium">{userId}</dd>
                            </div>
                        ) : null}
                        <div className="border-t border-zinc-200 pt-4 dark:border-zinc-800">
                            <div className="flex items-start justify-between gap-6">
                                <dt className="font-medium">{t('Total')}</dt>
                                <dd className="text-right font-semibold tabular-nums">{payLabel ?? '—'}</dd>
                            </div>
                        </div>
                    </dl>
                </div>

                <p className="mt-10 flex items-center gap-1.5 text-xs text-zinc-500 dark:text-zinc-400">
                    <LockIcon className="size-3.5 text-emerald-600 dark:text-emerald-500" />
                    {t('Secure checkout')}
                </p>
            </aside>

            <section className="flex flex-col px-6 py-8 sm:px-10 sm:py-10 lg:px-14 lg:py-12">
                {showingResult ? (
                    <div className="mx-auto w-full max-w-md space-y-6 pt-4">
                        <CheckoutResult result={result} amountLabel={payLabel} methodName={selected?.name} />
                        <Button type="button" variant="ghost" className="w-full" onClick={() => setResult(null)}>
                            {t('Pay another amount')}
                        </Button>
                    </div>
                ) : (
                    <form
                        className="mx-auto flex w-full max-w-md flex-1 flex-col gap-8"
                        autoComplete="off"
                        onSubmit={submit}
                    >
                        <h1 className="text-xl font-semibold tracking-tight">{t('Payment details')}</h1>

                        <div className="space-y-2">
                            <label htmlFor="collect-amount" className="text-sm font-medium">
                                {t('Amount')}
                            </label>
                            <div className="flex h-11 items-center gap-2 rounded-lg border border-zinc-200 bg-white px-3 focus-within:border-zinc-900 focus-within:ring-2 focus-within:ring-zinc-900/10 dark:border-zinc-700 dark:bg-zinc-950 dark:focus-within:border-zinc-200 dark:focus-within:ring-zinc-100/10">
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
                                    className="w-full border-0 bg-transparent text-base outline-none placeholder:text-zinc-400 tabular-nums"
                                />
                                <span className="shrink-0 text-sm text-zinc-500 dark:text-zinc-400">
                                    {selected?.currency || ''}
                                </span>
                            </div>
                            {range ? (
                                <p className="text-xs text-zinc-500 dark:text-zinc-400">
                                    {t('Allowed amount: {range} {currency}', {
                                        range,
                                        currency: selected?.currency || '',
                                    })}
                                </p>
                            ) : null}
                        </div>

                        <fieldset className="space-y-2">
                            <legend className="text-sm font-medium">{t('Payment method')}</legend>
                            <div className="overflow-hidden rounded-lg border border-zinc-200 dark:border-zinc-700">
                                {methods.map((method, index) => {
                                    const key = methodKey(method);
                                    const active = key === methodKeyValue;
                                    return (
                                        <label
                                            key={key}
                                            className={cn(
                                                'flex cursor-pointer items-center gap-3 px-3.5 py-3 text-sm transition-colors',
                                                index > 0 && 'border-t border-zinc-200 dark:border-zinc-700',
                                                active
                                                    ? 'bg-zinc-50 dark:bg-zinc-900'
                                                    : 'hover:bg-zinc-50/80 dark:hover:bg-zinc-900/40',
                                            )}
                                        >
                                            <span
                                                className={cn(
                                                    'flex size-4 shrink-0 items-center justify-center rounded-full border',
                                                    active
                                                        ? 'border-zinc-900 dark:border-zinc-100'
                                                        : 'border-zinc-300 dark:border-zinc-600',
                                                )}
                                            >
                                                {active ? (
                                                    <span className="size-2 rounded-full bg-zinc-900 dark:bg-zinc-100" />
                                                ) : null}
                                            </span>
                                            <input
                                                type="radio"
                                                name="pay-method"
                                                className="sr-only"
                                                checked={active}
                                                onChange={() => {
                                                    setMethodKeyValue(key);
                                                    setBankCode('');
                                                    setResult(null);
                                                }}
                                            />
                                            <span className="min-w-0 flex-1 truncate font-medium">{method.name}</span>
                                            <span className="shrink-0 text-xs uppercase tracking-wide text-zinc-500 dark:text-zinc-400">
                                                {method.currency}
                                            </span>
                                        </label>
                                    );
                                })}
                            </div>
                        </fieldset>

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

                        <div className="mt-auto space-y-3 pt-2">
                            <Button className="h-11 w-full text-[15px]" disabled={busy || !selected || !payLabel}>
                                {busy
                                    ? t('Processing...')
                                    : payLabel
                                      ? t('Pay {amount}', { amount: payLabel })
                                      : t('Pay')}
                            </Button>
                            <p className="text-center text-[11px] leading-relaxed text-zinc-500 dark:text-zinc-400">
                                {t('By paying you continue to the selected payment channel.')}
                            </p>
                        </div>
                    </form>
                )}
            </section>
        </div>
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
            <div className="space-y-3 rounded-lg border border-zinc-200 bg-zinc-50 p-4 text-sm dark:border-zinc-800 dark:bg-zinc-900">
                <p className="font-medium">{t('Continue in the payment window')}</p>
                <Button asChild className="w-full" variant="outline">
                    <a href={result.url}>{t('Open payment page')}</a>
                </Button>
            </div>
        );
    }

    if (result.kind === 'qrcode' && result.qrcode) {
        return (
            <div className="space-y-5 text-center">
                <div className="space-y-1">
                    {amountLabel ? (
                        <p className="font-serif text-3xl tracking-tight tabular-nums">{amountLabel}</p>
                    ) : null}
                    {methodName ? <p className="text-sm text-zinc-500 dark:text-zinc-400">{methodName}</p> : null}
                </div>
                <p className="text-sm font-medium">{t('Scan to pay')}</p>
                {isImageSrc(result.qrcode) ? (
                    <img
                        src={result.qrcode}
                        alt=""
                        className="mx-auto h-52 w-52 rounded-xl border border-zinc-200 bg-white object-contain p-3 dark:border-zinc-800"
                    />
                ) : (
                    <p className="break-all font-mono text-xs text-zinc-600 dark:text-zinc-300">{result.qrcode}</p>
                )}
            </div>
        );
    }

    if (result.params && Object.keys(result.params).length > 0) {
        return (
            <div className="space-y-4 rounded-lg border border-zinc-200 p-5 text-sm dark:border-zinc-800">
                {amountLabel ? <p className="font-serif text-2xl tracking-tight tabular-nums">{amountLabel}</p> : null}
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
