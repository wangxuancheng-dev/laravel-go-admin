import type { Currency } from '@/lib/currencies';

/** One recurring Stripe price from payments.CatalogPrices. */
export type StripePriceOption = {
    id: string;
    currency: string;
    unit_amount: number;
    nickname: string;
    product_name: string;
    interval: string;
};

/** Select label: `Pro Monthly · USD 29.00 / month (price_…)`. */
export function stripePriceLabel(price: StripePriceOption, currencies: Currency[] = []): string {
    const code = (price.currency || '').toUpperCase();
    const scale = currencies.find((c) => c.code === code)?.scale ?? 100;
    const major = scale <= 1 ? String(price.unit_amount) : (price.unit_amount / scale).toFixed(2);
    const name = price.nickname || price.product_name || price.id;
    const interval = price.interval ? ` / ${price.interval}` : '';
    const amount = code && price.unit_amount > 0 ? ` · ${code} ${major}${interval}` : '';
    return `${name}${amount} (${price.id})`;
}

export function stripePriceSelectOptions(
    prices: StripePriceOption[] = [],
    currencies: Currency[] = [],
): { value: string; label: string }[] {
    return prices
        .filter((price) => price.id)
        .map((price) => ({ value: price.id, label: stripePriceLabel(price, currencies) }));
}
