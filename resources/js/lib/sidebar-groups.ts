type Store = Record<string, boolean>;

function storageKey(consoleKey: string) {
    return `sidebar-groups:${consoleKey}`;
}

function readStore(consoleKey: string): Store {
    if (typeof window === 'undefined') return {};
    try {
        const raw = window.localStorage.getItem(storageKey(consoleKey));
        if (!raw) return {};
        const parsed = JSON.parse(raw) as unknown;
        if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return {};
        const store: Store = {};
        for (const [key, value] of Object.entries(parsed as Record<string, unknown>)) {
            if (typeof value === 'boolean') store[key] = value;
        }
        return store;
    } catch {
        return {};
    }
}

function writeStore(consoleKey: string, store: Store) {
    if (typeof window === 'undefined') return;
    window.localStorage.setItem(storageKey(consoleKey), JSON.stringify(store));
}

/** Saved preference when present; otherwise `fallback` (usually whether the route is under the group). */
export function sidebarGroupOpen(consoleKey: string, title: string, fallback: boolean): boolean {
    const store = readStore(consoleKey);
    if (Object.prototype.hasOwnProperty.call(store, title)) return store[title]!;
    return fallback;
}

export function setSidebarGroupOpen(consoleKey: string, title: string, open: boolean) {
    const store = readStore(consoleKey);
    store[title] = open;
    writeStore(consoleKey, store);
}
