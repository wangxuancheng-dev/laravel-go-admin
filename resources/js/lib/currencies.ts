import { usePage } from '@inertiajs/react';

import type { SharedProps } from '@/types';

/** One row from payments.Currencies (shared on every Inertia page). */
export type Currency = {
    code: string;
    name: string;
    /** Default channel units per whole currency unit. */
    scale: number;
};

/** Currencies shared from the server (payments.Currencies). */
export function useCurrencies(): Currency[] {
    return usePage<SharedProps>().props.currencies ?? [];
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
