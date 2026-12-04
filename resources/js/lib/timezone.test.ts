import { describe, expect, it } from 'vite-plus/test';

import { formatDateTime } from '@/lib/i18n';
import { dayRangeUTC, lastLocalDay, localInputToUTC } from '@/lib/timezone';

describe('timezone conversion', () => {
    it('maps a UTC+8 local input to the UTC instant', () => {
        expect(localInputToUTC('Asia/Shanghai', '2026-03-03T08:00:00')).toBe('2026-03-03T00:00:00.000Z');
        expect(localInputToUTC('UTC', '2026-03-03T08:00:00')).toBe('2026-03-03T08:00:00.000Z');
    });

    it('builds a half-open UTC day range in the selected zone', () => {
        expect(dayRangeUTC('Asia/Shanghai', '2026-03-03')).toEqual({
            from: '2026-03-02T16:00:00.000Z',
            to: '2026-03-03T16:00:00.000Z',
        });
        expect(dayRangeUTC('UTC', '2026-03-03')).toEqual({
            from: '2026-03-03T00:00:00.000Z',
            to: '2026-03-04T00:00:00.000Z',
        });
    });

    it('formats the same UTC instant differently for UTC and UTC+8', () => {
        const value = '2026-03-03T00:30:00.000Z';
        expect(formatDateTime('en', 'UTC', value)).toMatch(/03\/03\/2026.*00:30:00/);
        expect(formatDateTime('en', 'Asia/Shanghai', value)).toMatch(/03\/03\/2026.*08:30:00/);
    });

    it('shows a stored deadline as the last day it covers', () => {
        expect(lastLocalDay('Asia/Shanghai', '2026-12-31T16:00:00Z')).toBe('2026-12-31');
        expect(lastLocalDay('UTC', '2027-01-01T00:00:00Z')).toBe('2026-12-31');
        expect(lastLocalDay('UTC', null)).toBe('');
    });
});
