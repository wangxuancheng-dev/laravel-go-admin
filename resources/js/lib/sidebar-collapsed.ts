import { useSyncExternalStore } from 'react';

const storageKey = 'sidebar-collapsed';
const listeners = new Set<() => void>();
let current = detect();

function detect(): boolean {
    if (typeof window === 'undefined') return false;
    return window.localStorage.getItem(storageKey) === '1';
}

export function getSidebarCollapsed(): boolean {
    return current;
}

export function setSidebarCollapsed(collapsed: boolean) {
    current = collapsed;
    if (typeof window !== 'undefined') {
        window.localStorage.setItem(storageKey, collapsed ? '1' : '0');
    }
    listeners.forEach((listener) => listener());
}

export function toggleSidebarCollapsed() {
    setSidebarCollapsed(!current);
}

function subscribe(listener: () => void) {
    listeners.add(listener);
    return () => listeners.delete(listener);
}

/** Desktop sidebar icon-rail; stored in localStorage. */
export function useSidebarCollapsed() {
    return useSyncExternalStore(subscribe, getSidebarCollapsed, () => false);
}
