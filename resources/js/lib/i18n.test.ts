import { describe, expect, it } from 'vite-plus/test';

import { translate } from '@/lib/i18n';

describe('translate', () => {
    it('keeps English and fills placeholders', () => {
        expect(translate('en', 'Welcome back, {name}.', { name: 'Ada' })).toBe('Welcome back, Ada.');
    });

    it('translates UI strings and server flash messages', () => {
        expect(translate('zh', 'Welcome back, {name}.', { name: 'Ada' })).toBe('欢迎回来，Ada。');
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
