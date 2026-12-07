import { Head, usePage } from '@inertiajs/react';
import { useMemo, useState, type FormEvent } from 'react';

import { AuthShell } from '@/components/auth-shell';
import { SelectField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { RequestError, requestJSON } from '@/lib/http';
import { useT } from '@/lib/i18n';
import { amountRange } from '@/lib/payment-amount';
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

export default function Pay({ methods, banks }: { methods: Method[]; banks: Bank[] }) {
    const { props } = usePage<SharedProps>();
    const t = useT();
    const collectMethods = useMemo(() => methods.filter((m) => m.direction !== 'payout'), [methods]);

    return (
        <>
            <Head title={t('Pay')} />
            <AuthShell>
                <Card>
                    <CardHeader className="space-y-3">
                        {props.logo_url ? (
                            <img src={props.logo_url} alt="" className="mx-auto h-12 w-12 rounded-lg object-contain" />
                        ) : null}
                        <CardTitle className={props.logo_url ? 'text-center' : undefined}>
                            {props.name || t('Pay')}
                        </CardTitle>
                    </CardHeader>
                    <CardContent>
                        <CollectForm methods={collectMethods} banks={banks} />
                    </CardContent>
                </Card>
            </AuthShell>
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
        return <p className="text-sm text-zinc-500 dark:text-zinc-400">{t('No collect methods.')}</p>;
    }

    return (
        <div className="space-y-6">
            <form className="space-y-4" autoComplete="off" onSubmit={submit}>
                <fieldset className="space-y-2">
                    <legend className="text-sm font-medium text-zinc-900 dark:text-zinc-100">
                        {t('Payment method')}
                    </legend>
                    <div className="space-y-2">
                        {methods.map((method) => {
                            const key = methodKey(method);
                            const active = key === methodKeyValue;
                            return (
                                <label
                                    key={key}
                                    className={[
                                        'flex cursor-pointer items-center justify-between gap-3 rounded-lg border px-3 py-2.5 text-sm transition-colors',
                                        active
                                            ? 'border-zinc-900 bg-zinc-50 dark:border-zinc-100 dark:bg-zinc-900'
                                            : 'border-zinc-200 hover:border-zinc-400 dark:border-zinc-700 dark:hover:border-zinc-500',
                                    ].join(' ')}
                                >
                                    <span className="flex min-w-0 items-center gap-3">
                                        <input
                                            type="radio"
                                            name="pay-method"
                                            className="size-4 shrink-0"
                                            checked={active}
                                            onChange={() => {
                                                setMethodKeyValue(key);
                                                setBankCode('');
                                                setResult(null);
                                            }}
                                        />
                                        <span className="truncate font-medium">{method.name}</span>
                                    </span>
                                    <span className="shrink-0 font-mono text-xs text-zinc-500 dark:text-zinc-400">
                                        {method.currency}
                                    </span>
                                </label>
                            );
                        })}
                    </div>
                </fieldset>

                <TextField
                    id="collect-amount"
                    label={t('Amount')}
                    type="number"
                    min={selected?.min_amount || 1}
                    max={selected?.max_amount || undefined}
                    required
                    autoComplete="off"
                    autoFocus
                    value={amount}
                    onChange={(e) => setAmount(e.target.value)}
                    hint={
                        range && selected
                            ? t('Allowed amount: {range} {currency}', { range, currency: selected.currency })
                            : selected
                              ? selected.currency
                              : undefined
                    }
                />

                {needsBank || bankOptions.length > 0 ? (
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
                ) : null}

                <TextField
                    id="collect-user-id"
                    label={t('Order / user ID')}
                    name="pay-user-id"
                    autoComplete="off"
                    value={userId}
                    onChange={(e) => setUserId(e.target.value)}
                />

                {error ? <p className="text-sm text-red-600 dark:text-red-400">{error}</p> : null}

                <Button className="w-full" disabled={busy || !selected}>
                    {busy ? t('Processing...') : t('Pay')}
                </Button>
            </form>

            {result ? <CheckoutResult result={result} /> : null}
        </div>
    );
}

function CheckoutResult({ result }: { result: CollectResult }) {
    const t = useT();

    if (result.kind === 'redirect' && result.url) {
        return (
            <div className="space-y-3 rounded-lg border border-zinc-200 p-4 text-sm dark:border-zinc-800">
                <p className="font-medium">{t('Continue in the payment window')}</p>
                <Button asChild className="w-full" variant="outline">
                    <a href={result.url}>{t('Open payment page')}</a>
                </Button>
            </div>
        );
    }

    if (result.kind === 'qrcode' && result.qrcode) {
        return (
            <div className="space-y-3 rounded-lg border border-zinc-200 p-4 text-center text-sm dark:border-zinc-800">
                <p className="font-medium">{t('Scan to pay')}</p>
                {isImageSrc(result.qrcode) ? (
                    <img
                        src={result.qrcode}
                        alt=""
                        className="mx-auto h-48 w-48 rounded-md bg-white object-contain p-2"
                    />
                ) : (
                    <p className="break-all font-mono text-xs text-zinc-600 dark:text-zinc-300">{result.qrcode}</p>
                )}
            </div>
        );
    }

    if (result.params && Object.keys(result.params).length > 0) {
        return (
            <div className="space-y-3 rounded-lg border border-zinc-200 p-4 text-sm dark:border-zinc-800">
                <p className="font-medium">{t('Checkout result')}</p>
                <dl className="space-y-2">
                    {Object.entries(result.params).map(([key, value]) => (
                        <div key={key} className="grid gap-1 sm:grid-cols-[8rem_1fr]">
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
