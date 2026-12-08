/** Plan payment periods: calendar month/quarter/year, or plain days. */
export type PeriodUnit = 'day' | 'month' | 'quarter' | 'year';

export function normalizePeriodUnit(unit: string | null | undefined): PeriodUnit {
    switch ((unit ?? '').toLowerCase()) {
        case 'month':
            return 'month';
        case 'quarter':
            return 'quarter';
        case 'year':
            return 'year';
        default:
            return 'day';
    }
}

type Translate = (text: string, vars?: Record<string, string | number>) => string;

/** Short label for billing buttons, e.g. "1 month" or "45 days". */
export function formatPayPeriod(unit: string | null | undefined, count: number, t: Translate): string {
    const n = Math.max(1, Math.floor(count) || 1);
    switch (normalizePeriodUnit(unit)) {
        case 'year':
            return n === 1 ? t('1 year') : t('{count} years', { count: n });
        case 'quarter':
            return n === 1 ? t('1 quarter') : t('{count} quarters', { count: n });
        case 'month':
            return n === 1 ? t('1 month') : t('{count} months', { count: n });
        default:
            return `${n} ${t('days')}`;
    }
}
