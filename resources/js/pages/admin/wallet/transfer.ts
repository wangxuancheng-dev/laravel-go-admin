import type { Currency } from '@/lib/currencies';
import { useT } from '@/lib/i18n';
import { defaultWalletCurrency, walletCurrencyKey } from '@/lib/wallet-currency';
import type { AmountLimit } from './Settings';

export type Account = { id: number; currency: string; scale: number; balance: number };

export function emptyTransferForm(accounts: Account[], currencies: Currency[]) {
    return {
        currency_key: walletCurrencyKey(defaultWalletCurrency(accounts, currencies)),
        amount: '',
        note: '',
        reference: '',
        tx_hash: '',
        address: '',
        proof_media_id: null as number | null,
        payout_account_id: '',
    };
}

// The server reports currency and scale separately; both belong to the one currency select.
export function currencyError(errors: object) {
    const e = errors as Record<string, string | undefined>;
    return e.currency_key || e.currency || e.scale;
}

export function useAmountHint(limits: AmountLimit[]) {
    const t = useT();
    return (key: string, kind: 'deposit' | 'withdrawal') => {
        const row = limits.find((l) => walletCurrencyKey(l) === key);
        if (!row) return undefined;
        const min = row[`${kind}_min`],
            max = row[`${kind}_max`];
        return [
            min ? t('Minimum: {amount}', { amount: `${min} ${row.currency}` }) : '',
            max ? t('Maximum: {amount}', { amount: `${max} ${row.currency}` }) : '',
        ]
            .filter(Boolean)
            .join(' · ');
    };
}
