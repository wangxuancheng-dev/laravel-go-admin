import { isCryptoCurrency, useCurrencies, type Currency } from '@/lib/currencies';
import { intlOf, useLocale, type Locale } from '@/lib/i18n';

/** Formats a channel-unit amount (`scale` units per whole currency unit) with its currency code. */
export function useFormatAmount() {
    const locale = useLocale();
    const currencies = useCurrencies();
    return (amount: number, scale: number, currency: string) =>
        formatAmount(locale, currencies, amount, scale, currency);
}

export function formatAmount(
    locale: Locale,
    currencies: Currency[],
    amount: number,
    scale: number,
    currency: string,
): string {
    const digits = isCryptoCurrency(currency, currencies) ? 6 : 2;
    const text = new Intl.NumberFormat(intlOf(locale), { maximumFractionDigits: digits }).format(
        amount / Math.max(scale, 1),
    );
    return `${text} ${currency.toUpperCase()}`.trim();
}
