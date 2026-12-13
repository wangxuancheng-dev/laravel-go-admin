import { useSyncExternalStore } from 'react';

export type TableDensity = 'comfortable' | 'compact';

const storageKey = 'datatable.density';
const listeners = new Set<() => void>();
let current: TableDensity = detect();

function detect(): TableDensity {
    if (typeof window === 'undefined') return 'comfortable';
    try {
        return window.localStorage.getItem(storageKey) === 'compact' ? 'compact' : 'comfortable';
    } catch {
        return 'comfortable';
    }
}

export function setTableDensity(density: TableDensity) {
    current = density;
    try {
        if (density === 'compact') window.localStorage.setItem(storageKey, density);
        else window.localStorage.removeItem(storageKey);
    } catch {
        // Private mode / quota — preferences are best-effort.
    }
    listeners.forEach((listener) => listener());
}

function subscribe(listener: () => void) {
    listeners.add(listener);
    return () => listeners.delete(listener);
}

/** Row height for every table, one choice for the whole app. */
export function useTableDensity() {
    return useSyncExternalStore(
        subscribe,
        () => current,
        () => 'comfortable' as TableDensity,
    );
}
