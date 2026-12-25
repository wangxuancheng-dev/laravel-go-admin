import { describe, expect, it } from 'vite-plus/test';

import { formatDateTime } from '@/lib/i18n';
import { dayRangeUTC, lastLocalDay, localInputToUTC, utcToLocalInput, type Timezone } from '@/lib/timezone';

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

    it('follows DST in zones that observe it', () => {
        // Not in the catalog yet: proves the math has no fixed offset baked in.
        const newYork = 'America/New_York' as Timezone;
        expect(localInputToUTC(newYork, '2026-01-15T09:00')).toBe('2026-01-15T14:00:00.000Z');
        expect(localInputToUTC(newYork, '2026-07-15T09:00')).toBe('2026-07-15T13:00:00.000Z');
        expect(dayRangeUTC(newYork, '2026-03-08')).toEqual({
            from: '2026-03-08T05:00:00.000Z',
            to: '2026-03-09T04:00:00.000Z',
        });
        expect(lastLocalDay(newYork, '2026-07-16T04:00:00Z')).toBe('2026-07-15');
    });

    it('shows an instant as the local input that picks it', () => {
        expect(utcToLocalInput('Asia/Shanghai', '2026-12-31T16:05:30Z')).toBe('2027-01-01T00:05');
        expect(localInputToUTC('Asia/Shanghai', '2027-01-01T00:05')).toBe('2026-12-31T16:05:00.000Z');
    });
});
