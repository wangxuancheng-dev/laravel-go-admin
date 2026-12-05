import { describe, expect, it } from 'vitest';

import { brandInitials } from '@/lib/brand';

describe('brandInitials', () => {
    it('uses the first letters of Latin words', () => {
        expect(brandInitials('Laravel Go Admin')).toBe('LG');
        expect(brandInitials('Acme')).toBe('AC');
    });

    it('falls back when the name has no Latin letters', () => {
        expect(brandInitials('管理后台')).toBe('LG');
    });
});
