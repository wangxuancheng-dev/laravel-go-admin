import { useCallback, useSyncExternalStore } from 'react';

import {
    catalog,
    defaultLocale,
    htmlLangOf,
    intlOf,
    isLocale,
    localeFromTag,
    type Locale,
} from '@/lib/locales/catalog';
import { type Timezone, useTimezone } from '@/lib/timezone';

export type { Locale } from '@/lib/locales/catalog';
export { intlOf, localeOptions } from '@/lib/locales/catalog';

export type Vars = Record<string, string | number>;
export type Translate = (text: string, vars?: Vars) => string;

type Dictionary = Record<string, string>;

// One JSON file per locale, English source strings as keys. Plugins keep theirs
// beside their Go code (modules/<name>/zh.json), merged by file name. Only the
// active locale's files are fetched.
const localeFiles = {
    ...import.meta.glob<Dictionary>('./locales/*.json', { import: 'default' }),
    ...import.meta.glob<Dictionary>('/modules/*/*.json', { import: 'default' }),
};

const dictionaries: Partial<Record<Locale, Dictionary>> = { en: {} };

async function loadDictionary(locale: Locale): Promise<void> {
    if (dictionaries[locale]) return;
    const loaders = Object.entries(localeFiles)
        .filter(([path]) => path.endsWith(`/${locale}.json`))
        .map(([, load]) => load);
    const parts = await Promise.all(loaders.map((load) => load()));
    dictionaries[locale] = Object.assign({}, ...parts);
}

const storageKey = 'locale';
const listeners = new Set<() => void>();
let current: Locale = detect();
if (typeof document !== 'undefined') document.documentElement.lang = htmlLangOf(current);
// Every t() is synchronous, so the first render waits for the active locale.
// The SSR server answers visitors in any of them.
await (typeof window === 'undefined'
    ? Promise.all((Object.keys(catalog) as Locale[]).map(loadDictionary))
    : loadDictionary(current));

function readCookie(name: string): string | null {
    if (typeof document === 'undefined') return null;
    const match = document.cookie.match(new RegExp(`(?:^|; )${name}=([^;]*)`));
    return match ? decodeURIComponent(match[1]) : null;
}

function writeLocaleCookie(locale: Locale) {
    if (typeof document === 'undefined') return;
    document.cookie = `locale=${locale};path=/;max-age=31536000;samesite=lax`;
}

function detect(): Locale {
    if (typeof window === 'undefined') return defaultLocale;
    // The server rendered this page in the signed-in user's saved language,
    // which beats what this browser last used.
    const server = document.documentElement.dataset.locale;
    if (isLocale(server)) {
        writeLocaleCookie(server);
        return server;
    }
    const saved = window.localStorage.getItem(storageKey);
    if (isLocale(saved)) {
        writeLocaleCookie(saved);
        return saved;
    }
    const cookie = readCookie('locale');
    if (isLocale(cookie)) return cookie;
    const locale = localeFromTag(window.navigator.language);
    writeLocaleCookie(locale);
    return locale;
}

export function getLocale(): Locale {
    return current;
}

/**
 * Switches the UI language: at once when its dictionary is already loaded
 * (English always is), otherwise after fetching it.
 */
export function setLocale(locale: Locale): Promise<void> {
    if (!dictionaries[locale]) return loadDictionary(locale).then(() => setLocale(locale));
    current = locale;
    if (typeof window !== 'undefined') {
        window.localStorage.setItem(storageKey, locale);
        writeLocaleCookie(locale);
        document.documentElement.lang = htmlLangOf(locale);
    }
    listeners.forEach((listener) => listener());
    return Promise.resolve();
}

function subscribe(listener: () => void) {
    listeners.add(listener);
    return () => listeners.delete(listener);
}

function fill(template: string, vars?: Vars) {
    return template.replace(/\{(\w+)\}/g, (match, name: string) =>
        vars?.[name] !== undefined ? String(vars[name]) : match,
    );
}

/**
 * Translates an English UI string. Missing entries for any non-English locale
 * fall back to the English source text. Server flash / validation should
 * already be localized via internal/i18n.
 */
export function translate(locale: Locale, text: string, vars?: Vars): string {
    if (locale === 'en') return fill(text, vars);

    const exact = dictionaries[locale]?.[text];
    if (exact !== undefined) return fill(exact, vars);

    return fill(text, vars);
}

/** The English of a UI string shown in the current language, to store it and translate it again later. Other text stays as it is. */
export function englishOf(text: string): string {
    const dictionary = dictionaries[current] ?? {};
    return Object.keys(dictionary).find((key) => dictionary[key] === text) ?? text;
}

let rendered: Locale = defaultLocale;

/**
 * Sets the language the server renders a page in, which hydration starts
 * from. The SSR server shares this between requests, so call it right before
 * the (synchronous) render, as withApp in app.tsx does.
 */
export function setRenderedLocale(locale: string | undefined) {
    rendered = isLocale(locale) ? locale : defaultLocale;
}

export function useLocale(): Locale {
    return useSyncExternalStore(subscribe, getLocale, () => rendered);
}

export function useT(): Translate {
    const locale = useLocale();
    return useCallback((text: string, vars?: Vars) => translate(locale, text, vars), [locale]);
}

export function formatDateTime(locale: Locale, timezone: Timezone, value: string | null | undefined): string {
    if (!value) return '-';
    return new Date(value).toLocaleString(intlOf(locale), {
        timeZone: timezone,
        year: 'numeric',
        month: '2-digit',
        day: '2-digit',
        hour: '2-digit',
        minute: '2-digit',
        second: '2-digit',
        hourCycle: 'h23',
    });
}

/** Locale + selected timezone formatter for list/detail timestamps. */
export function useFormatDateTime() {
    const locale = useLocale();
    const timezone = useTimezone();
    return useCallback(
        (value: string | null | undefined) => formatDateTime(locale, timezone, value),
        [locale, timezone],
    );
}

const relativeUnits: [Intl.RelativeTimeFormatUnit, number][] = [
    ['year', 365 * 86400],
    ['month', 30 * 86400],
    ['day', 86400],
    ['hour', 3600],
    ['minute', 60],
];

/** How long ago (or until) value is, in the largest whole unit: "5 minutes ago", "5 分钟前". */
export function formatRelative(locale: Locale, value: string, now: number): string {
    const seconds = Math.trunc((new Date(value).getTime() - now) / 1000);
    const format = new Intl.RelativeTimeFormat(intlOf(locale), { numeric: 'auto' });
    for (const [unit, size] of relativeUnits) {
        if (Math.abs(seconds) >= size) return format.format(Math.trunc(seconds / size), unit);
    }
    return format.format(0, 'second');
}

export function formatDuration(ms: number, t: Translate): string {
    if (ms < 1000) return t('{ms} ms', { ms });
    const seconds = Math.round(ms / 1000);
    if (seconds < 60) return t('{seconds} s', { seconds });
    const minutes = Math.floor(seconds / 60) % 60;
    if (seconds < 3600) return t('{minutes} min {seconds} s', { minutes, seconds: seconds % 60 });
    return t('{hours} h {minutes} min {seconds} s', {
        hours: Math.floor(seconds / 3600),
        minutes,
        seconds: seconds % 60,
    });
}

export function formatBytes(bytes: number): string {
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    if (bytes < 1024 * 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
    return `${(bytes / 1024 / 1024 / 1024).toFixed(2)} GB`;
}
