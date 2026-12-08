import type { Currency } from '@/lib/currencies';

export type WalletCurrencyChoice = { currency: string; scale: number };

export function isCryptoCurrency(code: string): boolean {
    return ['USDT-TRC20', 'USDT-ERC20'].includes(code.toUpperCase());
}

/** Default wallet choices from the shared payments.Currencies list. */
export function walletCurrencyChoices(currencies: Currency[] = []): WalletCurrencyChoice[] {
    return currencies.map((c) => ({
        currency: c.code.toUpperCase(),
        scale: c.scale >= 1 ? c.scale : 1,
    }));
}

export function walletCurrencyKey(choice: WalletCurrencyChoice): string {
    return `${choice.currency}:${choice.scale}`;
}

export function parseWalletCurrencyKey(key: string): WalletCurrencyChoice {
    const [currency, scalePart] = key.split(':');
    const scale = Number(scalePart);
    return {
        currency: (currency || 'CNY').toUpperCase(),
        scale: Number.isFinite(scale) && scale >= 1 ? scale : 1,
    };
}

export function defaultWalletCurrency(
    accounts: WalletCurrencyChoice[] = [],
    currencies: Currency[] = [],
): WalletCurrencyChoice {
    if (accounts[0]) {
        return { currency: accounts[0].currency, scale: accounts[0].scale };
    }
    const known = walletCurrencyChoices(currencies);
    if (known[0]) {
        return known[0];
    }
    return { currency: 'CNY', scale: 100 };
}

/** Only existing wallet accounts (for withdrawals). */
export function walletAccountOptions(
    accounts: WalletCurrencyChoice[] = [],
    formatLabel?: (account: WalletCurrencyChoice) => string,
): { value: string; label: string }[] {
    const seen = new Set<string>();
    const out: { value: string; label: string }[] = [];
    for (const account of accounts) {
        const key = walletCurrencyKey(account);
        if (seen.has(key)) continue;
        seen.add(key);
        out.push({
            value: key,
            label: formatLabel ? formatLabel(account) : account.currency,
        });
    }
    return out;
}

/** Existing accounts first, then shared currencies not already listed. */
export function walletCurrencyOptions(
    accounts: WalletCurrencyChoice[] = [],
    currencies: Currency[] = [],
): { value: string; label: string }[] {
    const seen = new Set<string>();
    const out: { value: string; label: string }[] = [];
    const currencyScales = new Map<string, Set<number>>();
    const known = walletCurrencyChoices(currencies);
    for (const { currency, scale } of [...accounts, ...known]) {
        const scales = currencyScales.get(currency) ?? new Set<number>();
        scales.add(scale);
        currencyScales.set(currency, scales);
    }

    const push = (choice: WalletCurrencyChoice) => {
        const key = walletCurrencyKey(choice);
        if (seen.has(key)) return;
        seen.add(key);
        const showScale = (currencyScales.get(choice.currency)?.size ?? 0) > 1;
        out.push({
            value: key,
            label: showScale ? `${choice.currency} · ${choice.scale}` : choice.currency,
        });
    };

    for (const account of accounts) {
        push({ currency: account.currency, scale: account.scale });
    }
    for (const choice of known) {
        push(choice);
    }
    return out;
}
