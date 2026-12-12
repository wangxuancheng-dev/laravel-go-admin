import { beforeAll, describe, expect, it } from 'vite-plus/test';

import { formatRelative, setLocale, translate } from '@/lib/i18n';

// The test browser starts in English; fetch the Chinese dictionary once.
beforeAll(() => setLocale('zh'));

describe('translate', () => {
    it('keeps English and fills placeholders', () => {
        expect(translate('en', 'Restore "{name}"?', { name: 'Ada' })).toBe('Restore "Ada"?');
    });

    it('translates UI strings and server flash messages', () => {
        expect(translate('zh', 'Restore "{name}"?', { name: 'Ada' })).toBe('确定恢复「Ada」吗？');
        expect(translate('zh', 'Tenant suspended.')).toBe('租户已暂停。');
    });

    it('translates fixed validation copy still shown through the UI dictionary', () => {
        expect(translate('zh', 'The password field must contain at least one number.')).toBe(
            '密码必须包含至少一个数字。',
        );
    });

    it('merges plugin dictionaries from modules/<name>/zh.json', () => {
        expect(translate('zh', 'DingTalk group')).toBe('钉钉群');
    });

    it('falls back to the English text', () => {
        expect(translate('zh', 'Something nobody translated')).toBe('Something nobody translated');
    });
});

describe('formatRelative', () => {
    const now = Date.parse('2026-12-06T12:00:00Z');

    it('uses the largest whole unit', () => {
        expect(formatRelative('en', '2026-12-06T11:59:30Z', now)).toBe('now');
        expect(formatRelative('en', '2026-12-06T11:55:00Z', now)).toBe('5 minutes ago');
        expect(formatRelative('en', '2026-12-06T10:30:00Z', now)).toBe('1 hour ago');
        expect(formatRelative('zh', '2026-12-03T12:00:00Z', now)).toBe('3天前');
    });
});
