import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test';

function mockMatchMedia(matches = false) {
    Object.defineProperty(window, 'matchMedia', {
        writable: true,
        configurable: true,
        value: (query: string) => ({
            matches,
            media: query,
            onchange: null,
            addListener: () => {},
            removeListener: () => {},
            addEventListener: () => {},
            removeEventListener: () => {},
            dispatchEvent: () => false,
        }),
    });
}

describe('theme', () => {
    beforeEach(() => {
        vi.resetModules();
        mockMatchMedia(false);
        window.localStorage.clear();
        document.documentElement.classList.remove('dark');
    });

    afterEach(() => {
        window.localStorage.clear();
        document.documentElement.classList.remove('dark');
    });

    it('resolveTheme returns explicit themes as-is', async () => {
        const { resolveTheme } = await import('@/lib/theme');
        expect(resolveTheme('light')).toBe('light');
        expect(resolveTheme('dark')).toBe('dark');
    });

    it('setTheme persists and toggles the dark class', async () => {
        const { applyTheme, getTheme, setTheme } = await import('@/lib/theme');
        setTheme('dark');
        expect(getTheme()).toBe('dark');
        expect(window.localStorage.getItem('theme')).toBe('dark');
        expect(document.documentElement.classList.contains('dark')).toBe(true);

        setTheme('light');
        expect(document.documentElement.classList.contains('dark')).toBe(false);

        applyTheme('dark');
        expect(document.documentElement.classList.contains('dark')).toBe(true);
    });
});
