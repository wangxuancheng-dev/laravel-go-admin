import { usePage } from '@inertiajs/react';

import type { SharedProps } from '@/types';

/** One row from payments.Currencies (shared on every Inertia page). */
export type Currency = {
    code: string;
    name: string;
    /** Default channel units per whole currency unit. */
    scale: number;
    /** Omitted or "fiat" for bank-style; "crypto" for chain fields. */
    kind?: 'fiat' | 'crypto';
};

/** Currencies shared from the server (payments.Currencies). */
export function useCurrencies(): Currency[] {
    return usePage<SharedProps>().props.currencies ?? [];
}

/** True when the shared currency list marks this code as crypto. */
export function isCryptoCurrency(code: string, currencies: Currency[] = []): boolean {
    const upper = code.trim().toUpperCase();
    const row = currencies.find((c) => c.code.toUpperCase() === upper);
    return row?.kind === 'crypto';
}

/** Select options: `CNY — Chinese Yuan`. Optionally keep a current code not in the list. */
export function currencySelectOptions(
    currencies: Currency[] = [],
    opts?: { current?: string; translate?: (name: string) => string },
): { value: string; label: string }[] {
    const labelOf = opts?.translate ?? ((name: string) => name);
    const list = currencies.map((c) => ({
        value: c.code,
        label: `${c.code} — ${labelOf(c.name)}`,
    }));
    const current = (opts?.current ?? '').trim().toUpperCase();
    if (current && !list.some((option) => option.value.toUpperCase() === current)) {
        list.unshift({ value: current, label: current });
    }
    return list;
}
