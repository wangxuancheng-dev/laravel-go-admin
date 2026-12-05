import { useSyncExternalStore } from 'react';

import type { MenuItem } from '@/types';

export type ConsoleTab = { href: string; title: string };

const maxTabs = 20;
const emptyTabs: ConsoleTab[] = [];
const listeners = new Set<() => void>();
let tabs: ConsoleTab[] = emptyTabs;
let storageKey = '';

function notify() {
    listeners.forEach((listener) => listener());
}

function readStorage(key: string): ConsoleTab[] {
    if (typeof window === 'undefined') return [];
    try {
        const raw = window.sessionStorage.getItem(key);
        if (!raw) return [];
        const parsed = JSON.parse(raw) as unknown;
        if (!Array.isArray(parsed)) return [];
        return parsed.filter(
            (item): item is ConsoleTab =>
                Boolean(item) &&
                typeof item === 'object' &&
                typeof (item as ConsoleTab).href === 'string' &&
                typeof (item as ConsoleTab).title === 'string',
        );
    } catch {
        return [];
    }
}

function writeStorage(key: string, next: ConsoleTab[]) {
    if (typeof window === 'undefined') return;
    window.sessionStorage.setItem(key, JSON.stringify(next));
}

function stripQuery(url: string) {
    return url.split('?')[0];
}

/** Longest menu prefix match for a path (list pages and nested create/edit). */
export function matchMenu(path: string, menus: MenuItem[]): MenuItem | undefined {
    return menus
        .filter((item) => {
            if (path === item.href) return true;
            if (item.href === '/') return false;
            return path.startsWith(`${item.href}/`);
        })
        .sort((a, b) => b.href.length - a.href.length)[0];
}

/** True when `href` is the best (longest) menu match for `path` — avoids `/billing` lighting up on `/billing/plan`. */
export function menuActive(path: string, href: string, menus: MenuItem[]): boolean {
    return matchMenu(path, menus)?.href === href;
}

export function tabTitleFor(path: string, menus: MenuItem[], translate: (key: string) => string): string {
    const exact = menus.find((item) => item.href === path);
    if (exact) return translate(exact.title);

    const match = matchMenu(path, menus);
    if (!match) return path;

    if (path.endsWith('/create')) {
        return `${translate('Create')} · ${translate(match.title)}`;
    }
    if (path.endsWith('/edit')) {
        return `${translate('Edit')} · ${translate(match.title)}`;
    }
    return translate(match.title);
}

function ensureStorage(consoleKey: string) {
    const key = `console-tabs:${consoleKey}`;
    if (storageKey === key) return;
    storageKey = key;
    tabs = readStorage(key);
}

export function getConsoleTabs(consoleKey: string): ConsoleTab[] {
    ensureStorage(consoleKey);
    return tabs;
}

export function touchConsoleTab(consoleKey: string, href: string, title: string) {
    ensureStorage(consoleKey);
    const path = stripQuery(href);
    const existing = tabs.find((tab) => tab.href === path);
    if (existing) {
        if (existing.title !== title) {
            tabs = tabs.map((tab) => (tab.href === path ? { href: path, title } : tab));
            writeStorage(storageKey, tabs);
            notify();
        }
        return;
    }
    tabs = [...tabs, { href: path, title }].slice(-maxTabs);
    writeStorage(storageKey, tabs);
    notify();
}

export function closeConsoleTab(consoleKey: string, href: string): ConsoleTab[] {
    ensureStorage(consoleKey);
    const path = stripQuery(href);
    const next = tabs.filter((tab) => tab.href !== path);
    tabs = next.length === 0 ? emptyTabs : next;
    writeStorage(storageKey, tabs);
    notify();
    return tabs;
}

export function closeOtherConsoleTabs(consoleKey: string, href: string) {
    ensureStorage(consoleKey);
    const path = stripQuery(href);
    const next = tabs.filter((tab) => tab.href === path);
    tabs = next.length === 0 ? emptyTabs : next;
    writeStorage(storageKey, tabs);
    notify();
}

export function closeAllConsoleTabs(consoleKey: string) {
    ensureStorage(consoleKey);
    tabs = emptyTabs;
    writeStorage(storageKey, tabs);
    notify();
}

export function closeConsoleTabsToLeft(consoleKey: string, href: string) {
    ensureStorage(consoleKey);
    const path = stripQuery(href);
    const index = tabs.findIndex((tab) => tab.href === path);
    if (index <= 0) return;
    tabs = tabs.slice(index);
    writeStorage(storageKey, tabs);
    notify();
}

export function closeConsoleTabsToRight(consoleKey: string, href: string) {
    ensureStorage(consoleKey);
    const path = stripQuery(href);
    const index = tabs.findIndex((tab) => tab.href === path);
    if (index < 0 || index >= tabs.length - 1) return;
    tabs = tabs.slice(0, index + 1);
    writeStorage(storageKey, tabs);
    notify();
}

function subscribe(listener: () => void) {
    listeners.add(listener);
    return () => listeners.delete(listener);
}

/** Visited console pages as tabs; stored in sessionStorage per console. */
export function useConsoleTabs(consoleKey: string) {
    ensureStorage(consoleKey);
    return useSyncExternalStore(
        subscribe,
        () => getConsoleTabs(consoleKey),
        () => emptyTabs,
    );
}
