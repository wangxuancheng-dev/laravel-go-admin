import { useSyncExternalStore } from 'react';

const listeners = new Set<() => void>();
const storageKey = (list: string) => `filters-open:${list}`;

function isOpen(list: string): boolean {
    try {
        return window.localStorage.getItem(storageKey(list)) === '1';
    } catch {
        return false;
    }
}

function setOpen(list: string, open: boolean) {
    try {
        if (open) window.localStorage.setItem(storageKey(list), '1');
        else window.localStorage.removeItem(storageKey(list));
    } catch {
        // Private mode / quota — preferences are best-effort.
    }
    listeners.forEach((listener) => listener());
}

function subscribe(listener: () => void) {
    listeners.add(listener);
    return () => listeners.delete(listener);
}

/** Whether a list shows its less used filters; folded at first, then as the person left it. */
export function useFiltersOpen(list: string) {
    const open = useSyncExternalStore(
        subscribe,
        () => isOpen(list),
        () => false,
    );
    return [open, (next: boolean) => setOpen(list, next)] as const;
}
