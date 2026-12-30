import { usePage } from '@inertiajs/react';
import { useEffect, useSyncExternalStore } from 'react';

import { englishOf } from '@/lib/i18n';
import type { MenuItem, SharedProps } from '@/types';

/** `title` is stored in English and translated when shown, so tabs follow the language. */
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

/** Pathname used as the tab's identity (filters stay on `href`). */
export function tabPath(url: string) {
    return url.split('?')[0];
}

export function sameTab(a: string, b: string) {
    return tabPath(a) === tabPath(b);
}

/** Longest menu prefix match for a path (list pages and nested create/edit). */
export function matchMenu(path: string, menus: MenuItem[]): MenuItem | undefined {
    const bare = tabPath(path);
    return menus
        .filter((item) => {
            if (bare === item.href) return true;
            if (item.href === '/') return false;
            return bare.startsWith(`${item.href}/`);
        })
        .sort((a, b) => b.href.length - a.href.length)[0];
}

/** True when `href` is the best (longest) menu match for `path` — avoids `/billing` lighting up on `/billing/plan`. */
export function menuActive(path: string, href: string, menus: MenuItem[]): boolean {
    return matchMenu(path, menus)?.href === href;
}

export function tabTitleFor(
    path: string,
    menus: MenuItem[],
    translate: (key: string) => string,
    fallback?: string,
): string {
    const bare = tabPath(path);
    const exact = menus.find((item) => item.href === bare);
    if (exact) return translate(exact.title);

    const match = matchMenu(bare, menus);
    if (!match) return fallback || bare;

    if (bare.endsWith('/create')) {
        return `${translate('Create')} · ${translate(match.title)}`;
    }
    if (bare.endsWith('/edit')) {
        return `${translate('Edit')} · ${translate(match.title)}`;
    }
    return fallback || translate(match.title);
}

/** Names the page's tab after its title; a page in the menu keeps the menu's name. */
export function useConsoleTabTitle(title: string) {
    const { url, props } = usePage<SharedProps>();
    useEffect(() => {
        if (!title || !props.console || !props.menus) return;
        if (props.menus.some((item) => item.href === tabPath(url))) return;
        touchConsoleTab(props.console, url, englishOf(title));
    }, [props.console, props.menus, title, url]);
}

function ensureStorage(consoleKey: string) {
    // v2: titles in English; v1 tabs also hold addresses from before the /admin prefix.
    const key = `console-tabs:v2:${consoleKey}`;
    if (storageKey === key) return;
    storageKey = key;
    tabs = readStorage(key);
}

export function getConsoleTabs(consoleKey: string): ConsoleTab[] {
    ensureStorage(consoleKey);
    return tabs;
}

/**
 * Open or refresh a tab. Identity is the pathname; `href` keeps the latest
 * query string so list filters survive switching away and back.
 */
export function touchConsoleTab(consoleKey: string, href: string, title: string) {
    ensureStorage(consoleKey);
    const path = tabPath(href);
    const existing = tabs.find((tab) => tabPath(tab.href) === path);
    if (existing) {
        if (existing.href !== href || existing.title !== title) {
            tabs = tabs.map((tab) => (tabPath(tab.href) === path ? { href, title } : tab));
            writeStorage(storageKey, tabs);
            notify();
        }
        return;
    }
    tabs = [...tabs, { href, title }].slice(-maxTabs);
    writeStorage(storageKey, tabs);
    notify();
}

export function closeConsoleTab(consoleKey: string, href: string): ConsoleTab[] {
    ensureStorage(consoleKey);
    const path = tabPath(href);
    const next = tabs.filter((tab) => tabPath(tab.href) !== path);
    tabs = next.length === 0 ? emptyTabs : next;
    writeStorage(storageKey, tabs);
    notify();
    return tabs;
}

export function closeOtherConsoleTabs(consoleKey: string, href: string) {
    ensureStorage(consoleKey);
    const path = tabPath(href);
    const next = tabs.filter((tab) => tabPath(tab.href) === path);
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
    const path = tabPath(href);
    const index = tabs.findIndex((tab) => tabPath(tab.href) === path);
    if (index <= 0) return;
    tabs = tabs.slice(index);
    writeStorage(storageKey, tabs);
    notify();
}

export function closeConsoleTabsToRight(consoleKey: string, href: string) {
    ensureStorage(consoleKey);
    const path = tabPath(href);
    const index = tabs.findIndex((tab) => tabPath(tab.href) === path);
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
