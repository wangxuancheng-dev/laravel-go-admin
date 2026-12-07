/** Common wallet currencies and their channel amount scales. */
export const WALLET_CURRENCIES = [
    { currency: 'CNY', scale: 100 },
    { currency: 'VND', scale: 1 },
    { currency: 'USD', scale: 100 },
    { currency: 'USDT-TRC20', scale: 1_000_000 },
    { currency: 'USDT-ERC20', scale: 1_000_000 },
] as const;

export function isCryptoCurrency(code: string): boolean {
    return ['USDT-TRC20', 'USDT-ERC20'].includes(code.toUpperCase());
}

export type WalletCurrencyChoice = { currency: string; scale: number };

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

export function defaultWalletCurrency(accounts: WalletCurrencyChoice[] = []): WalletCurrencyChoice {
    if (accounts[0]) {
        return { currency: accounts[0].currency, scale: accounts[0].scale };
    }
    return { currency: WALLET_CURRENCIES[0].currency, scale: WALLET_CURRENCIES[0].scale };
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

/** Existing accounts first, then known currencies not already listed. */
export function walletCurrencyOptions(accounts: WalletCurrencyChoice[] = []): { value: string; label: string }[] {
    const seen = new Set<string>();
    const out: { value: string; label: string }[] = [];
    const currencyScales = new Map<string, Set<number>>();
    for (const { currency, scale } of [...accounts, ...WALLET_CURRENCIES]) {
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
    for (const known of WALLET_CURRENCIES) {
        push({ currency: known.currency, scale: known.scale });
    }
    return out;
}
