import { useSyncExternalStore } from 'react';

export type ShellWidth = 'comfortable' | 'full';

const storageKey = 'shell-width';
const listeners = new Set<() => void>();
let current: ShellWidth = detect();

function detect(): ShellWidth {
    if (typeof window === 'undefined') return 'comfortable';
    const saved = window.localStorage.getItem(storageKey);
    if (saved === 'comfortable' || saved === 'full') return saved;
    return 'comfortable';
}

export function getShellWidth(): ShellWidth {
    return current;
}

export function setShellWidth(width: ShellWidth) {
    current = width;
    if (typeof window !== 'undefined') {
        window.localStorage.setItem(storageKey, width);
    }
    listeners.forEach((listener) => listener());
}

function subscribe(listener: () => void) {
    listeners.add(listener);
    return () => listeners.delete(listener);
}

/** Comfortable (max-w-7xl) or full-bleed shell; stored in localStorage. */
export function useShellWidth() {
    return useSyncExternalStore(subscribe, getShellWidth, () => 'comfortable' as const);
}
