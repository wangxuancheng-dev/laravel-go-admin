/** Common wallet currencies and their channel amount scales. */
export const WALLET_CURRENCIES = [
    { currency: 'CNY', scale: 100 },
    { currency: 'VND', scale: 1 },
    { currency: 'USD', scale: 100 },
] as const;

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
    const currencyCounts = new Map<string, number>();
    for (const account of accounts) {
        currencyCounts.set(account.currency, (currencyCounts.get(account.currency) ?? 0) + 1);
    }
    for (const known of WALLET_CURRENCIES) {
        if (!currencyCounts.has(known.currency)) currencyCounts.set(known.currency, 0);
    }

    const push = (choice: WalletCurrencyChoice) => {
        const key = walletCurrencyKey(choice);
        if (seen.has(key)) return;
        seen.add(key);
        const showScale = (currencyCounts.get(choice.currency) ?? 0) > 1;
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
