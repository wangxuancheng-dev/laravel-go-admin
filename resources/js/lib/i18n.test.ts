import { beforeAll, describe, expect, it } from 'vite-plus/test';

import { englishOf, formatDuration, formatRelative, setLocale, translate, type Vars } from '@/lib/i18n';

// The test browser starts in English; fetch the Chinese dictionary once.
beforeAll(() => setLocale('zh'));

describe('translate', () => {
    it('keeps English and fills placeholders', () => {
        expect(translate('en', 'Restore "{name}"?', { name: 'Ada' })).toBe('Restore "Ada"?');
    });

    it('translates UI strings', () => {
        expect(translate('zh', 'Restore "{name}"?', { name: 'Ada' })).toBe('确定恢复「Ada」吗？');
    });

    it('merges plugin dictionaries from modules/<name>/zh.json', () => {
        expect(translate('zh', 'DingTalk group')).toBe('钉钉群');
    });

    it('gives a key one translation, whichever plugins are installed', () => {
        const seen: Record<string, string> = {};
        const conflicts = [];
        const files = import.meta.glob<Record<string, string>>(['./locales/zh.json', '../../../modules/*/zh.json'], {
            eager: true,
            import: 'default',
        });
        for (const [file, words] of Object.entries(files)) {
            for (const [key, text] of Object.entries(words)) {
                if ((seen[key] ??= text) !== text) conflicts.push(`${file}: ${key}`);
            }
        }
        expect(conflicts).toEqual([]);
    });

    it('falls back to the English text', () => {
        expect(translate('zh', 'Something nobody translated')).toBe('Something nobody translated');
    });
});

describe('englishOf', () => {
    it('finds the English of a translated string and leaves other text alone', () => {
        expect(englishOf('客服设置')).toBe('Support settings');
        expect(englishOf('Acme 公司')).toBe('Acme 公司');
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

describe('formatDuration', () => {
    const en = (text: string, vars?: Vars) => translate('en', text, vars);
    const zh = (text: string, vars?: Vars) => translate('zh', text, vars);

    it('splits like the server: ms under a second, then whole seconds, minutes and hours', () => {
        expect(formatDuration(350, en)).toBe('350 ms');
        expect(formatDuration(1499, en)).toBe('1 s');
        expect(formatDuration(65_000, en)).toBe('1 min 5 s');
        expect(formatDuration(3_723_000, en)).toBe('1 h 2 min 3 s');
    });

    it('translates the units', () => {
        expect(formatDuration(3_723_000, zh)).toBe('1 时 2 分 3 秒');
    });
});
