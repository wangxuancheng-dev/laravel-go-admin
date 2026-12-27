import { describe, expect, it } from 'vite-plus/test';

import { chatLanguages, findLanguage, languageOptions } from '@/lib/chat-languages';

describe('chat languages', () => {
    it('finds the exact tag before the same language', () => {
        expect(findLanguage(chatLanguages, 'zh-tw')?.value).toBe('zh-TW');
        expect(findLanguage(chatLanguages, 'en-US')?.value).toBe('en');
        expect(findLanguage(chatLanguages, '')).toBeUndefined();
    });

    it('offers the reader’s language under their own tag, known or not', () => {
        const values = languageOptions('zh').map((l) => l.value);
        expect(values).toContain('zh');
        expect(values).not.toContain('zh-CN');
        expect(languageOptions('it')[0].value).toBe('it');
    });
});
