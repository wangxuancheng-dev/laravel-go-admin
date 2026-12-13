import { useSyncExternalStore } from 'react';

export type Theme = 'light' | 'dark' | 'system';
export type ResolvedTheme = 'light' | 'dark';

const storageKey = 'theme';
const listeners = new Set<() => void>();
let current: Theme = detect();

export function isTheme(value: string | null | undefined): value is Theme {
    return value === 'light' || value === 'dark' || value === 'system';
}

function detect(): Theme {
    if (typeof window === 'undefined') return 'system';
    const saved = window.localStorage.getItem(storageKey);
    if (isTheme(saved)) return saved;
    return 'system';
}

function systemPrefersDark() {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return false;
    return window.matchMedia('(prefers-color-scheme: dark)').matches;
}

export function resolveTheme(theme: Theme = current): ResolvedTheme {
    if (theme === 'system') return systemPrefersDark() ? 'dark' : 'light';
    return theme;
}

export function applyTheme(theme: Theme = current) {
    if (typeof document === 'undefined') return;
    document.documentElement.classList.toggle('dark', resolveTheme(theme) === 'dark');
}

export function getTheme(): Theme {
    return current;
}

export function setTheme(theme: Theme) {
    current = theme;
    if (typeof window !== 'undefined') {
        window.localStorage.setItem(storageKey, theme);
    }
    applyTheme(theme);
    listeners.forEach((listener) => listener());
}

function subscribe(listener: () => void) {
    listeners.add(listener);
    return () => listeners.delete(listener);
}

/** Light / dark / system preference; stored in localStorage. */
export function useTheme() {
    return useSyncExternalStore(subscribe, getTheme, () => 'system' as const);
}

export function useResolvedTheme(): ResolvedTheme {
    const theme = useTheme();
    return useSyncExternalStore(
        (listener) => {
            const unsub = subscribe(listener);
            if (typeof window === 'undefined') return unsub;
            const media = window.matchMedia('(prefers-color-scheme: dark)');
            media.addEventListener('change', listener);
            return () => {
                unsub();
                media.removeEventListener('change', listener);
            };
        },
        () => resolveTheme(theme),
        () => 'light' as const,
    );
}

if (typeof window !== 'undefined') {
    applyTheme(current);
    if (typeof window.matchMedia === 'function') {
        window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => {
            if (current === 'system') {
                applyTheme('system');
                listeners.forEach((listener) => listener());
            }
        });
    }
}
