import { router, useForm } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { SelectField, SwitchField, TextField } from '@/components/form-fields';
import { SensitiveValue } from '@/components/sensitive-value';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter, DialogTitle } from '@/components/ui/dialog';
import { useDiscardConfirm, useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useVisitLock } from '@/lib/visit-lock';
import { isCryptoCurrency, parseWalletCurrencyKey, walletCurrencyKey } from '@/lib/wallet-currency';

export type Bank = { currency: string; code: string; name: string };
export type PayoutAccount = {
    id: number;
    label: string;
    bank_code: string;
    bank_name: string;
    account_name: string;
    account_no: string;
    account_type: string;
    currency: string;
    is_default: boolean;
};
export type AmountLimit = {
    currency: string;
    scale: number;
    deposit_min: number;
    deposit_max: number;
    withdrawal_min: number;
    withdrawal_max: number;
};
type Option = { value: string; label: string };

export function PayoutAccounts({
    accounts,
    banks,
    currencies,
}: {
    accounts: PayoutAccount[];
    banks: Bank[];
    currencies: Option[];
}) {
    const t = useT();
    const [edit, setEdit] = useState<PayoutAccount | 'new' | null>(null);
    const { busy, confirmThen } = useVisitLock();
    const codes = [
        ...new Set([
            ...currencies.map((c) => parseWalletCurrencyKey(c.value).currency),
            ...accounts.map((a) => a.currency),
        ]),
    ].filter((code) => !isCryptoCurrency(code));
    return (
        <section className="space-y-3">
            <Button type="button" onClick={() => setEdit('new')}>
                {t('Add payout account')}
            </Button>
            {accounts.length === 0 && <p className="text-sm text-muted-foreground">{t('No payout accounts.')}</p>}
            {accounts.map((a) => (
                <div key={a.id} className="flex flex-wrap items-center justify-between gap-3 rounded-md border p-3">
                    <div>
                        <p>
                            {a.label} · {a.currency}
                            {a.is_default ? ` · ${t('Default account')}` : ''}
                        </p>
                        <p className="text-sm text-muted-foreground">
                            {[a.bank_name, a.account_name].filter(Boolean).join(' · ')}
                            {' · '}
                            <SensitiveValue type="payout_account" id={a.id} field="account_no" value={a.account_no} />
                            {a.account_type ? ` · ${a.account_type}` : ''}
                        </p>
                    </div>
                    <div className="flex gap-2">
                        <Button variant="outline" size="sm" onClick={() => setEdit(a)}>
                            {t('Edit')}
                        </Button>
                        <Button
                            disabled={busy}
                            variant="outline"
                            size="sm"
                            onClick={() =>
                                confirmThen({ title: t('Delete payout account?'), confirmLabel: t('Delete') }, (opts) =>
                                    router.delete(`/admin/wallet/accounts/${a.id}`, opts),
                                )
                            }
                        >
                            {t('Delete')}
                        </Button>
                    </div>
                </div>
            ))}
            {edit !== null && (
                <AccountDialog
                    account={edit === 'new' ? null : edit}
                    codes={codes}
                    banks={banks}
                    close={() => setEdit(null)}
                />
            )}
        </section>
    );
}

function AccountDialog({
    account,
    codes,
    banks,
    close,
}: {
    account: PayoutAccount | null;
    codes: string[];
    banks: Bank[];
    close: () => void;
}) {
    const t = useT();
    const form = useForm({
        label: account?.label ?? '',
        currency: account?.currency ?? codes[0] ?? 'CNY',
        bank_code: account?.bank_code ?? '',
        bank_name: account?.bank_name ?? '',
        account_name: account?.account_name ?? '',
        account_no: account?.account_no ?? '',
        account_type: account?.account_type ?? '',
        is_default: account?.is_default ?? false,
    });
    const discard = useDiscardConfirm(form.isDirty);
    const available = banks.filter((b) => b.currency === form.data.currency);
    const [custom, setCustom] = useState(Boolean(account && !available.some((b) => b.code === account.bank_code)));
    function submit(e: FormEvent) {
        e.preventDefault();
        const options = { preserveScroll: true, onSuccess: close };
        if (account) form.put(`/admin/wallet/accounts/${account.id}`, options);
        else form.post('/admin/wallet/accounts', options);
    }
    return (
        <Dialog open onOpenChange={(open) => !open && discard(close)}>
            <DialogContent className="max-h-[90vh] overflow-y-auto">
                <DialogTitle>{account ? t('Edit payout account') : t('Add payout account')}</DialogTitle>
                <form className="grid gap-3 sm:grid-cols-2" onSubmit={submit}>
                    <TextField
                        id="account-label"
                        label={t('Label')}
                        required
                        value={form.data.label}
                        error={form.errors.label}
                        onChange={(e) => form.setData('label', e.target.value)}
                    />
                    <SelectField
                        id="account-currency"
                        label={t('Currency')}
                        value={form.data.currency}
                        error={form.errors.currency}
                        options={codes.map((c) => ({ value: c, label: c }))}
                        onChange={(currency) => {
                            form.setData({ ...form.data, currency, bank_code: '', bank_name: '' });
                            setCustom(false);
                        }}
                    />
                    {available.length > 0 && (
                        <SelectField
                            id="account-bank"
                            label={t('Bank')}
                            error={form.errors.bank_code}
                            value={custom ? 'other' : form.data.bank_code}
                            options={[
                                ...available.map((b) => ({ value: b.code, label: b.name })),
                                { value: 'other', label: t('Other bank') },
                            ]}
                            onChange={(choice) => {
                                setCustom(choice === 'other');
                                form.setData({
                                    ...form.data,
                                    bank_code: choice === 'other' ? '' : choice,
                                    bank_name: '',
                                });
                            }}
                        />
                    )}
                    {(available.length === 0 || custom) && (
                        <>
                            <TextField
                                id="account-bank-code"
                                label={t('Bank code')}
                                required
                                value={form.data.bank_code}
                                error={form.errors.bank_code}
                                onChange={(e) => form.setData('bank_code', e.target.value)}
                            />
                            <TextField
                                id="account-bank-name"
                                label={t('Bank name')}
                                required
                                value={form.data.bank_name}
                                error={form.errors.bank_name}
                                onChange={(e) => form.setData('bank_name', e.target.value)}
                            />
                        </>
                    )}
                    <TextField
                        id="account-name"
                        label={t('Account name')}
                        required
                        value={form.data.account_name}
                        error={form.errors.account_name}
                        onChange={(e) => form.setData('account_name', e.target.value)}
                    />
                    <TextField
                        id="account-number"
                        label={t('Account number')}
                        required
                        value={form.data.account_no}
                        error={form.errors.account_no}
                        onChange={(e) => form.setData('account_no', e.target.value)}
                    />
                    <TextField
                        id="account-type"
                        label={t('Account type')}
                        value={form.data.account_type}
                        error={form.errors.account_type}
                        onChange={(e) => form.setData('account_type', e.target.value)}
                    />
                    <SwitchField
                        id="default-account"
                        label={t('Default account')}
                        checked={form.data.is_default}
                        onCheckedChange={(v) => form.setData('is_default', v)}
                    />
                    <DialogFooter className="sm:col-span-2">
                        <Button type="button" variant="outline" onClick={close}>
                            {t('Cancel')}
                        </Button>
                        <Button disabled={form.processing}>{t('Save')}</Button>
                    </DialogFooter>
                </form>
            </DialogContent>
        </Dialog>
    );
}

export function AmountLimits({ limits, currencies }: { limits: AmountLimit[]; currencies: Option[] }) {
    const t = useT();
    const [key, setKey] = useState(currencies[0].value);
    const row = limits.find((l) => walletCurrencyKey(l) === key);
    return (
        <section className="max-w-lg space-y-3">
            <SelectField id="limit-currency" label={t('Currency')} value={key} options={currencies} onChange={setKey} />
            <LimitForm key={key} currencyKey={key} row={row} />
        </section>
    );
}

function LimitForm({ currencyKey, row }: { currencyKey: string; row?: AmountLimit }) {
    const t = useT();
    const form = useForm({
        ...parseWalletCurrencyKey(currencyKey),
        deposit_min: String(row?.deposit_min ?? 0),
        deposit_max: String(row?.deposit_max ?? 0),
        withdrawal_min: String(row?.withdrawal_min ?? 0),
        withdrawal_max: String(row?.withdrawal_max ?? 0),
    });
    useUnsavedChanges(form.isDirty && !form.processing);
    const fields = {
        deposit_min: 'Minimum deposit',
        deposit_max: 'Maximum deposit',
        withdrawal_min: 'Minimum withdrawal',
        withdrawal_max: 'Maximum withdrawal',
    } as const;
    function submit(e: FormEvent) {
        e.preventDefault();
        form.transform((data) => ({
            ...data,
            deposit_min: Number(data.deposit_min),
            deposit_max: Number(data.deposit_max),
            withdrawal_min: Number(data.withdrawal_min),
            withdrawal_max: Number(data.withdrawal_max),
        }));
        form.post('/admin/wallet/limits', { preserveScroll: true, onSuccess: () => form.setDefaults() });
    }
    return (
        <form className="grid gap-3 sm:grid-cols-2" onSubmit={submit}>
            {(Object.keys(fields) as (keyof typeof fields)[]).map((field) => (
                <TextField
                    key={field}
                    id={field}
                    type="number"
                    min={0}
                    label={t(fields[field])}
                    value={form.data[field]}
                    error={form.errors[field]}
                    onChange={(e) => form.setData(field, e.target.value)}
                />
            ))}
            <p className="text-sm text-muted-foreground sm:col-span-2">
                {t('Limits use whole currency units. Zero means no limit.')}
            </p>
            <Button disabled={form.processing}>{t('Save')}</Button>
        </form>
    );
}
