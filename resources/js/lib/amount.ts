import { useLocale } from '@/lib/i18n';

/** Formats a channel-unit amount (`scale` units per whole currency unit) with its currency code. */
export function useFormatAmount() {
    const locale = useLocale();
    return (amount: number, scale: number, currency: string) => {
        const text = new Intl.NumberFormat(locale === 'zh' ? 'zh-CN' : 'en-US', { maximumFractionDigits: 2 }).format(
            amount / Math.max(scale, 1),
        );
        return `${text} ${currency.toUpperCase()}`.trim();
    };
}
