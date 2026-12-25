import { describe, expect, it } from 'vitest';

import { linkParts } from '@/lib/linkify';

describe('linkParts', () => {
    it('finds web links among the text', () => {
        expect(linkParts('See https://example.com/a?b=1 now')).toEqual([
            { text: 'See ' },
            { text: 'https://example.com/a?b=1', href: 'https://example.com/a?b=1' },
            { text: ' now' },
        ]);
    });

    it('leaves sentence punctuation and CJK text out of the link', () => {
        expect(linkParts('Open http://a.com/x.')).toEqual([
            { text: 'Open ' },
            { text: 'http://a.com/x', href: 'http://a.com/x' },
            { text: '.' },
        ]);
        expect(linkParts('网址https://a.com，谢谢')).toEqual([
            { text: '网址' },
            { text: 'https://a.com', href: 'https://a.com' },
            { text: '，谢谢' },
        ]);
    });

    it('opens www. links over https and ignores other schemes', () => {
        expect(linkParts('www.a.com')).toEqual([{ text: 'www.a.com', href: 'https://www.a.com' }]);
        expect(linkParts('javascript:alert(1)')).toEqual([{ text: 'javascript:alert(1)' }]);
    });
});
