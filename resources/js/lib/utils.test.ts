import { describe, expect, it } from 'vite-plus/test';

import { slugify } from '@/lib/utils';

describe('slugify', () => {
    it('matches the server slug rule', () => {
        expect(slugify('Hello, Laravel Go Admin!')).toBe('hello-laravel-go-admin');
        expect(slugify('  --Draft 2--  ')).toBe('draft-2');
    });

    it('leaves nothing for a title without latin letters or digits', () => {
        expect(slugify('你好')).toBe('');
    });
});
