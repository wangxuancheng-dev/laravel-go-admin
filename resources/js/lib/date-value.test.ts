import { describe, expect, it } from 'vite-plus/test';

import { formatDateTimeLocalValue, formatDateValue, parseDateTimeLocalValue, parseDateValue } from '@/lib/date-value';

describe('date-value', () => {
    it('round-trips YYYY-MM-DD in local time', () => {
        const date = parseDateValue('2026-03-04');
        expect(date?.getFullYear()).toBe(2026);
        expect(date?.getMonth()).toBe(2);
        expect(date?.getDate()).toBe(4);
        expect(formatDateValue(date!)).toBe('2026-03-04');
    });

    it('round-trips datetime-local values', () => {
        const parts = parseDateTimeLocalValue('2026-03-04T08:30');
        expect(formatDateTimeLocalValue(parts.date, parts.hour, parts.minute)).toBe('2026-03-04T08:30');
        expect(formatDateTimeLocalValue(undefined, '08', '30')).toBe('');
    });
});
