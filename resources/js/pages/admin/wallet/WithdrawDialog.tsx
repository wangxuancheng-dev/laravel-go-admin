import { useForm } from '@inertiajs/react';
import { useMemo, useState, type FormEvent } from 'react';

import { SelectField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter, DialogTitle } from '@/components/ui/dialog';
import { useFormatAmount } from '@/lib/amount';
import { useCurrencies } from '@/lib/currencies';
import { useDiscardConfirm } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { isCryptoCurrency, parseWalletCurrencyKey, walletAccountOptions } from '@/lib/wallet-currency';
import { ProofField } from './ProofField';
import type { AmountLimit, PayoutAccount } from './Settings';
import { currencyError, emptyTransferForm, useAmountHint, type Account } from './transfer';

// The parent remounts this dialog (via key) each time it opens, so the form starts fresh.
export function WithdrawDialog({
    open,
    onClose,
    accounts,
    limits,
    payoutAccounts,
    privateProof,
}: {
    open: boolean;
    onClose: () => void;
    accounts: Account[];
    limits: AmountLimit[];
    payoutAccounts: PayoutAccount[];
    privateProof: boolean;
}) {
    const t = useT();
    const currencies = useCurrencies();
    const formatAmount = useFormatAmount();
    const amountHint = useAmountHint(limits);
    const [uploading, setUploading] = useState(false);

    function defaultPayout(key: string) {
        const currency = parseWalletCurrencyKey(key).currency;
        return payoutAccounts.find((a) => a.currency === currency && a.is_default)?.id.toString() ?? '';
    }

    const initial = emptyTransferForm(accounts, currencies);
    const form = useForm({ ...initial, payout_account_id: defaultPayout(initial.currency_key) });
    const discard = useDiscardConfirm(form.isDirty);
    form.transform((data) => {
        const choice = parseWalletCurrencyKey(data.currency_key);
        const crypto = isCryptoCurrency(choice.currency, currencies);
        return {
            currency: choice.currency,
            scale: choice.scale,
            amount: Number(data.amount) || 0,
            note: data.note,
            reference: crypto || data.payout_account_id ? '' : data.reference,
            address: crypto ? data.address : '',
            payout_account_id: !crypto && data.payout_account_id ? Number(data.payout_account_id) : null,
            proof_media_id: data.proof_media_id,
        };
    });

    const currency = parseWalletCurrencyKey(form.data.currency_key).currency;
    const crypto = isCryptoCurrency(currency, currencies);
    const savedAccounts = payoutAccounts.filter((a) => a.currency === currency);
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

    function close() {
        if (!uploading) onClose();
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        if (uploading) return;
        form.post('/admin/wallet/withdrawals', { onSuccess: onClose });
    }

    return (
        <Dialog open={open} onOpenChange={(next) => !next && discard(close)}>
            <DialogContent className="max-h-[90vh] max-w-lg overflow-y-auto">
                <DialogTitle>{t('Withdraw')}</DialogTitle>
                <form className="mt-4 grid gap-3 sm:grid-cols-2" autoComplete="off" onSubmit={submit}>
                    <SelectField
                        id="withdraw-currency"
                        label={t('Currency')}
                        options={accountOptions}
                        value={form.data.currency_key}
                        onChange={(value) =>
                            form.setData({
                                ...form.data,
                                currency_key: value,
                                payout_account_id: defaultPayout(value),
                                reference: '',
                                address: '',
                            })
                        }
                        error={currencyError(form.errors)}
                    />
                    <TextField
                        id="withdraw-amount"
                        label={t('Amount')}
                        type="number"
                        min={1}
                        value={form.data.amount}
                        onChange={(e) => form.setData('amount', e.target.value)}
                        error={form.errors.amount}
                        hint={amountHint(form.data.currency_key, 'withdrawal')}
                    />
                    <div className="sm:col-span-2">
                        {crypto ? (
                            <TextField
                                id="withdraw-address"
                                label={t('Withdrawal address')}
                                required
                                value={form.data.address}
                                error={form.errors.address}
                                onChange={(e) => form.setData('address', e.target.value)}
                            />
                        ) : (
                            <div className="space-y-3">
                                {savedAccounts.length > 0 && (
                                    <SelectField
                                        id="withdraw-payout"
                                        label={t('Payout account')}
                                        allowEmpty
                                        emptyLabel={t('Enter account manually')}
                                        value={form.data.payout_account_id}
                                        error={form.errors.payout_account_id}
                                        options={savedAccounts.map((a) => ({
                                            value: String(a.id),
                                            label: `${a.label} · ${a.bank_name} · ${a.account_no}`,
                                        }))}
                                        onChange={(v) => form.setData('payout_account_id', v)}
                                    />
                                )}
                                {!form.data.payout_account_id && (
                                    <TextField
                                        id="withdraw-reference"
                                        label={t('Receiving account')}
                                        value={form.data.reference}
                                        onChange={(e) => form.setData('reference', e.target.value)}
                                        error={form.errors.reference}
                                        hint={t('Bank, account name and number for the platform payout.')}
                                    />
                                )}
                            </div>
                        )}
                    </div>
                    <ProofField
                        kind="withdrawal"
                        privateUpload={privateProof}
                        value={form.data.proof_media_id}
                        onChange={(id) => form.setData('proof_media_id', id)}
                        busy={uploading}
                        onBusy={setUploading}
                        error={form.errors.proof_media_id}
                    />
                    <div className="sm:col-span-2">
                        <TextField
                            id="withdraw-note"
                            label={t('Note')}
                            value={form.data.note}
                            onChange={(e) => form.setData('note', e.target.value)}
                            error={form.errors.note}
                        />
                    </div>
                    <DialogFooter className="sm:col-span-2">
                        <Button type="button" variant="outline" onClick={close}>
                            {t('Cancel')}
                        </Button>
                        <Button disabled={uploading || form.processing}>{t('Submit request')}</Button>
                    </DialogFooter>
                </form>
            </DialogContent>
        </Dialog>
    );
}
