import { Head } from '@inertiajs/react';
import { useMemo, useState, type FormEvent } from 'react';

import { RadioField, SelectField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { RequestError, requestJSON } from '@/lib/http';
import { useT } from '@/lib/i18n';
import { amountRange } from '@/lib/payment-amount';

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

export default function Pay({ methods, banks }: { methods: Method[]; banks: Bank[] }) {
    const t = useT();
    const collectMethods = useMemo(() => methods.filter((m) => m.direction === 'collect'), [methods]);
    const payoutMethods = useMemo(() => methods.filter((m) => m.direction === 'payout'), [methods]);
    const [mode, setMode] = useState<'collect' | 'payout'>(collectMethods.length ? 'collect' : 'payout');

    return (
        <div className="min-h-screen bg-zinc-50 text-zinc-900 dark:bg-zinc-950 dark:text-zinc-50">
            <Head title={t('Pay')} />
            <div className="mx-auto max-w-lg px-4 py-10">
                <h1 className="mb-6 text-2xl font-semibold tracking-tight">{t('Pay')}</h1>
                <RadioField
                    id="pay-mode"
                    label={t('Direction')}
                    value={mode}
                    onChange={(value) => setMode(value as 'collect' | 'payout')}
                    options={[
                        { value: 'collect', label: t('Collect') },
                        { value: 'payout', label: t('Payout') },
                    ]}
                />
                <div className="mt-6">
                    {mode === 'collect' ? (
                        <CollectForm methods={collectMethods} banks={banks} />
                    ) : (
                        <PayoutForm methods={payoutMethods} banks={banks} />
                    )}
                </div>
            </div>
        </div>
    );
}

function AmountField({
    id,
    method,
    value,
    onChange,
}: {
    id: string;
    method?: Method;
    value: string;
    onChange: (value: string) => void;
}) {
    const t = useT();
    const range = method && amountRange(method);
    return (
        <TextField
            id={id}
            label={t('Amount')}
            type="number"
            min={method?.min_amount || 1}
            max={method?.max_amount || undefined}
            required
            autoComplete="off"
            value={value}
            onChange={(e) => onChange(e.target.value)}
            hint={
                range && method
                    ? t('Allowed amount: {range} {currency}', { range, currency: method.currency })
                    : undefined
            }
        />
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
    const bankOptions = useMemo(() => {
        if (!selected) return [];
        const list = banks.filter((b) => !b.currency || b.currency === selected.currency);
        return list.map((b) => ({
            value: b.code,
            label: b.currency ? `${b.name} (${b.currency})` : b.name,
        }));
    }, [banks, selected]);
    const showBankSelect = needsBank || bankOptions.length > 0;

    const methodOptions = useMemo(
        () => methods.map((m) => ({ value: methodKey(m), label: `${m.name} (${m.currency})` })),
        [methods],
    );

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
            setResult(body);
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
        <Card>
            <CardHeader>
                <CardTitle>{t('Collect')}</CardTitle>
            </CardHeader>
            <CardContent>
                <form className="space-y-4" autoComplete="off" onSubmit={submit}>
                    <SelectField
                        id="collect-method"
                        label={t('Payment method')}
                        value={methodKeyValue}
                        onChange={(value) => {
                            setMethodKeyValue(value);
                            setBankCode('');
                        }}
                        options={methodOptions}
                    />
                    <AmountField id="collect-amount" method={selected} value={amount} onChange={setAmount} />
                    {showBankSelect ? (
                        <SelectField
                            id="collect-bank"
                            label={t('Bank')}
                            value={bankCode}
                            onChange={setBankCode}
                            options={bankOptions}
                            allowEmpty={!needsBank}
                            emptyLabel={t('None')}
                            hint={
                                needsBank
                                    ? t('Select the bank for deposit.')
                                    : t('Optional. Leave blank if only the account number is needed.')
                            }
                        />
                    ) : null}
                    <TextField
                        id="collect-user-id"
                        label={t('User ID')}
                        name="pay-user-id"
                        autoComplete="off"
                        value={userId}
                        onChange={(e) => setUserId(e.target.value)}
                    />
                    {error ? <p className="text-sm text-red-600">{error}</p> : null}
                    <Button disabled={busy}>{busy ? t('Processing...') : t('Pay')}</Button>
                </form>
                {result ? <CheckoutResult result={result} /> : null}
            </CardContent>
        </Card>
    );
}

function PayoutForm({ methods, banks }: { methods: Method[]; banks: Bank[] }) {
    const t = useT();
    const [methodKeyValue, setMethodKeyValue] = useState(methods[0] ? methodKey(methods[0]) : '');
    const [amount, setAmount] = useState('');
    const [bankCode, setBankCode] = useState('');
    const [accountNo, setAccountNo] = useState('');
    const [accountName, setAccountName] = useState('');
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [done, setDone] = useState(false);

    const selected = methods.find((m) => methodKey(m) === methodKeyValue);
    const needsBank = Boolean(selected?.requires_bank);
    const bankOptions = useMemo(() => {
        if (!selected) return [];
        const list = banks.filter((b) => !b.currency || b.currency === selected.currency);
        return list.map((b) => ({
            value: b.code,
            label: b.currency ? `${b.name} (${b.currency})` : b.name,
        }));
    }, [banks, selected]);
    const showBankSelect = needsBank || bankOptions.length > 0;

    const methodOptions = useMemo(
        () => methods.map((m) => ({ value: methodKey(m), label: `${m.name} (${m.currency})` })),
        [methods],
    );

    async function submit(event: FormEvent) {
        event.preventDefault();
        setError(null);
        setDone(false);
        const parsed = parseMethodKey(methodKeyValue);
        if (!parsed) return;
        if (needsBank && !bankCode.trim()) {
            setError(t('Select the bank of the receiving card.'));
            return;
        }
        setBusy(true);
        try {
            await requestJSON('/api/public/v1/payments/payout', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    source: parsed.source,
                    source_id: parsed.source_id,
                    amount: Number(amount),
                    unified_bank_code: bankCode.trim(),
                    account_no: accountNo,
                    account_name: accountName,
                }),
            });
            setDone(true);
        } catch (err) {
            setError(err instanceof RequestError ? err.message : t('Something went wrong on our side.'));
        } finally {
            setBusy(false);
        }
    }

    if (methods.length === 0) {
        return <p className="text-sm text-zinc-500 dark:text-zinc-400">{t('No payout methods.')}</p>;
    }

    return (
        <Card>
            <CardHeader>
                <CardTitle>{t('Payout')}</CardTitle>
            </CardHeader>
            <CardContent>
                <form className="space-y-4" autoComplete="off" onSubmit={submit}>
                    <SelectField
                        id="payout-method"
                        label={t('Payment method')}
                        value={methodKeyValue}
                        onChange={(value) => {
                            setMethodKeyValue(value);
                            setBankCode('');
                        }}
                        options={methodOptions}
                    />
                    <AmountField id="payout-amount" method={selected} value={amount} onChange={setAmount} />
                    {showBankSelect ? (
                        <SelectField
                            id="payout-bank"
                            label={t('Bank')}
                            value={bankCode}
                            onChange={setBankCode}
                            options={bankOptions}
                            allowEmpty={!needsBank}
                            emptyLabel={t('None')}
                            hint={
                                needsBank
                                    ? t('Select the bank of the receiving card.')
                                    : t('Optional. Leave blank if only the account number is needed.')
                            }
                        />
                    ) : (
                        <TextField
                            id="payout-bank-code"
                            label={t('Bank code')}
                            name="pay-bank-code"
                            autoComplete="off"
                            value={bankCode}
                            onChange={(e) => setBankCode(e.target.value)}
                            hint={t('Optional. Leave blank if only the account number is needed.')}
                        />
                    )}
                    <TextField
                        id="payout-account-no"
                        label={t('Account number')}
                        name="pay-account-no"
                        autoComplete="off"
                        required
                        value={accountNo}
                        onChange={(e) => setAccountNo(e.target.value)}
                    />
                    <TextField
                        id="payout-account-name"
                        label={t('Account name')}
                        name="pay-account-name"
                        autoComplete="off"
                        required
                        value={accountName}
                        onChange={(e) => setAccountName(e.target.value)}
                    />
                    {error ? <p className="text-sm text-red-600">{error}</p> : null}
                    {done ? (
                        <p className="text-sm text-emerald-700 dark:text-emerald-400">{t('Payout submitted.')}</p>
                    ) : null}
                    <Button disabled={busy}>{busy ? t('Processing...') : t('Submit payout')}</Button>
                </form>
            </CardContent>
        </Card>
    );
}

function CheckoutResult({ result }: { result: CollectResult }) {
    const t = useT();

    return (
        <div className="mt-6 space-y-3 rounded-md border border-zinc-200 p-4 text-sm dark:border-zinc-800">
            <p className="font-medium">{t('Checkout result')}</p>
            <p className="text-zinc-500 dark:text-zinc-400">
                {t('Result kind')}: <span className="font-mono">{result.kind}</span>
            </p>
            {result.url ? (
                <p>
                    <a href={result.url} className="break-all text-zinc-900 underline dark:text-zinc-100">
                        {result.url}
                    </a>
                </p>
            ) : null}
            {result.qrcode ? (
                <p className="break-all font-mono text-xs text-zinc-600 dark:text-zinc-300">{result.qrcode}</p>
            ) : null}
            {result.params && Object.keys(result.params).length > 0 ? (
                <pre className="overflow-x-auto rounded bg-zinc-100 p-2 text-xs dark:bg-zinc-900">
                    {JSON.stringify(result.params, null, 2)}
                </pre>
            ) : null}
        </div>
    );
}
