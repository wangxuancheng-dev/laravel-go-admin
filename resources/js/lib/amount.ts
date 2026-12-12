import { intlOf, useLocale } from '@/lib/i18n';

/** Formats a channel-unit amount (`scale` units per whole currency unit) with its currency code. */
export function useFormatAmount() {
    const locale = useLocale();
    return (amount: number, scale: number, currency: string) => {
        const text = new Intl.NumberFormat(intlOf(locale), { maximumFractionDigits: 2 }).format(
            amount / Math.max(scale, 1),
        );
        return `${text} ${currency.toUpperCase()}`.trim();
    };
}
