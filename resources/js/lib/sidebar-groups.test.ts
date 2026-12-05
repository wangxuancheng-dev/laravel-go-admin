import { afterEach, describe, expect, it } from 'vite-plus/test';

import { setSidebarGroupOpen, sidebarGroupOpen } from '@/lib/sidebar-groups';

describe('sidebar-groups', () => {
    afterEach(() => {
        window.localStorage.clear();
    });

    it('falls back before any preference is saved', () => {
        expect(sidebarGroupOpen('tenant', 'API', true)).toBe(true);
        expect(sidebarGroupOpen('tenant', 'API', false)).toBe(false);
    });

    it('persists open and closed preferences without affecting other groups', () => {
        setSidebarGroupOpen('tenant', 'API', true);
        expect(sidebarGroupOpen('tenant', 'API', false)).toBe(true);
        expect(sidebarGroupOpen('tenant', 'System', true)).toBe(true);

        setSidebarGroupOpen('tenant', 'API', false);
        expect(sidebarGroupOpen('tenant', 'API', true)).toBe(false);
        expect(sidebarGroupOpen('tenant', 'System', true)).toBe(true);
    });
});
