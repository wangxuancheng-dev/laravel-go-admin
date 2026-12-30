import { useForm } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { SelectField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter, DialogTitle } from '@/components/ui/dialog';
import { useCurrencies } from '@/lib/currencies';
import { useDiscardConfirm } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { isCryptoCurrency, parseWalletCurrencyKey } from '@/lib/wallet-currency';
import { ProofField } from './ProofField';
import type { AmountLimit } from './Settings';
import { currencyError, emptyTransferForm, useAmountHint, type Account } from './transfer';

type Mode = 'online' | 'review';

// The parent remounts this dialog (via key) each time it opens, so the form starts fresh.
export function TopUpDialog({
    open,
    onClose,
    accounts,
    limits,
    currencyOptions,
    privateProof,
    canTopUp,
    payURL,
    canRequestDeposit,
}: {
    open: boolean;
    onClose: () => void;
    accounts: Account[];
    limits: AmountLimit[];
    currencyOptions: { value: string; label: string }[];
    privateProof: boolean;
    canTopUp: boolean;
    /** The visitors' pay page, which may be on another domain. */
    payURL: string;
    canRequestDeposit: boolean;
}) {
    const t = useT();
    const currencies = useCurrencies();
    const amountHint = useAmountHint(limits);
    const [uploading, setUploading] = useState(false);
    const [mode, setMode] = useState<Mode>(canRequestDeposit ? 'review' : 'online');

    const form = useForm(emptyTransferForm(accounts, currencies));
    const discard = useDiscardConfirm(form.isDirty);
    form.transform((data) => {
        const choice = parseWalletCurrencyKey(data.currency_key);
        const crypto = isCryptoCurrency(choice.currency, currencies);
        return {
            currency: choice.currency,
            scale: choice.scale,
            amount: Number(data.amount) || 0,
            note: data.note,
            reference: crypto ? '' : data.reference,
            tx_hash: crypto ? data.tx_hash : '',
            proof_media_id: data.proof_media_id,
        };
    });
    const crypto = isCryptoCurrency(parseWalletCurrencyKey(form.data.currency_key).currency, currencies);

    const modeOptions: { value: Mode; label: string }[] = [];
    if (canRequestDeposit) modeOptions.push({ value: 'review', label: t('Request review') });
    if (canTopUp) modeOptions.push({ value: 'online', label: t('Pay online') });

    function close() {
        if (!uploading) onClose();
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        if (uploading) return;
        form.post('/admin/wallet/deposits', { onSuccess: onClose });
    }

    return (
        <Dialog open={open} onOpenChange={(next) => !next && discard(close)}>
            <DialogContent className="max-h-[90vh] max-w-lg overflow-y-auto">
                <DialogTitle>{t('Top up')}</DialogTitle>
                <div className="mt-4 space-y-4">
                    {modeOptions.length > 1 ? (
                        <SelectField
                            id="top-up-mode"
                            label={t('Method')}
                            options={modeOptions}
                            value={mode}
                            disabled={uploading}
                            onChange={(value) => setMode(value as Mode)}
                        />
                    ) : null}

                    {mode === 'online' && canTopUp ? (
                        <div className="space-y-3">
                            <p className="text-sm text-zinc-600 dark:text-zinc-400">
                                {t('Continue on the payment page to pay with an enabled channel.')}
                            </p>
                            <DialogFooter>
                                <Button type="button" variant="outline" onClick={close}>
                                    {t('Cancel')}
                                </Button>
                                <Button asChild>
                                    <a href={payURL}>{t('Open payment page')}</a>
                                </Button>
                            </DialogFooter>
                        </div>
                    ) : null}

                    {mode === 'review' && canRequestDeposit ? (
                        <form className="grid gap-3 sm:grid-cols-2" autoComplete="off" onSubmit={submit}>
                            <SelectField
                                id="deposit-currency"
                                label={t('Currency')}
                                options={currencyOptions}
                                value={form.data.currency_key}
                                onChange={(value) => form.setData('currency_key', value)}
                                error={currencyError(form.errors)}
                            />
                            <TextField
                                id="deposit-amount"
                                label={t('Amount')}
                                type="number"
                                min={1}
                                value={form.data.amount}
                                onChange={(e) => form.setData('amount', e.target.value)}
                                error={form.errors.amount}
                                hint={amountHint(form.data.currency_key, 'deposit')}
                            />
                            {crypto ? (
                                <TextField
                                    id="deposit-tx"
                                    label={t('Transaction hash')}
                                    required
                                    value={form.data.tx_hash}
                                    error={form.errors.tx_hash}
                                    onChange={(e) => form.setData('tx_hash', e.target.value)}
                                />
                            ) : (
                                <TextField
                                    id="deposit-reference"
                                    label={t('Bank reference')}
                                    value={form.data.reference}
                                    onChange={(e) => form.setData('reference', e.target.value)}
                                    error={form.errors.reference}
                                />
                            )}
                            <ProofField
                                kind="deposit"
                                privateUpload={privateProof}
                                value={form.data.proof_media_id}
                                onChange={(id) => form.setData('proof_media_id', id)}
                                busy={uploading}
                                onBusy={setUploading}
                                error={form.errors.proof_media_id}
                            />
                            <div className="sm:col-span-2">
                                <TextField
                                    id="deposit-note"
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
                    ) : null}
                </div>
            </DialogContent>
        </Dialog>
    );
}
