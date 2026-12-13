import { describe, expect, it } from 'vite-plus/test';

import { niceMax, periodChange, type DayPoint } from '@/components/trend-chart';

function series(values: number[]): DayPoint[] {
    return values.map((value, index) => ({ day: `2026-12-${String(index + 1).padStart(2, '0')}`, value }));
}

describe('niceMax', () => {
    it('rounds the top of the axis up to 1, 2 or 5 × 10ⁿ', () => {
        expect(niceMax(0)).toBe(1);
        expect(niceMax(7)).toBe(10);
        expect(niceMax(12)).toBe(20);
        expect(niceMax(380)).toBe(500);
        expect(niceMax(5000)).toBe(5000);
    });
});

describe('periodChange', () => {
    it('compares the last 7 days with the 7 before', () => {
        const points = series([...Array(7).fill(10), ...Array(7).fill(15)]);
        expect(periodChange(points, 7)).toEqual({ current: 105, previous: 70, change: 0.5 });
    });

    it('has no change without a full previous week or with nothing before', () => {
        expect(periodChange(series([1, 2, 3]), 7).change).toBeNull();
        expect(periodChange(series([...Array(7).fill(0), ...Array(7).fill(4)]), 7).change).toBeNull();
    });
});
