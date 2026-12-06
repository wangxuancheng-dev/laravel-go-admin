import { describe, expect, it } from 'vite-plus/test';

import { formatRelative, translate } from '@/lib/i18n';

describe('translate', () => {
    it('keeps English and fills placeholders', () => {
        expect(translate('en', 'Restore "{name}"?', { name: 'Ada' })).toBe('Restore "Ada"?');
    });

    it('translates UI strings and server flash messages', () => {
        expect(translate('zh', 'Restore "{name}"?', { name: 'Ada' })).toBe('确定恢复「Ada」吗？');
        expect(translate('zh', 'Tenant suspended.')).toBe('租户已暂停。');
    });

    it('translates validation messages with their field names', () => {
        expect(translate('zh', 'The admin email field is required.')).toBe('管理员邮箱不能为空。');
        expect(translate('zh', 'The password field must be at least 8 characters.')).toBe('密码至少需要 8 个字符。');
        expect(
            translate('zh', 'The password field must contain at least one uppercase and one lowercase letter.'),
        ).toBe('密码必须同时包含大写和小写字母。');
        expect(translate('zh', 'Backup 20261203-101500.000.sqlite written.')).toBe(
            '已写入备份 20261203-101500.000.sqlite。',
        );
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
