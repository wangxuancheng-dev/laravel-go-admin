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

type ModuleLocaleFile = Partial<Record<Locale, Record<string, string>>> & { default?: Record<string, string> };

// Plugins keep locale files beside their Go code (modules/<name>/zh.ts). Any
// file whose name is a registered locale code is merged into that dictionary.
const moduleLocaleFiles = Object.entries(import.meta.glob<ModuleLocaleFile>('/modules/*/*.ts', { eager: true }));

function buildDictionaries(): Record<Locale, Record<string, string>> {
    const out = {} as Record<Locale, Record<string, string>>;
    for (const id of Object.keys(catalog) as Locale[]) {
        out[id] = { ...catalog[id].messages };
    }
    for (const [path, mod] of moduleLocaleFiles) {
        const code = path.split('/').pop()?.replace(/\.ts$/, '');
        if (!isLocale(code)) continue;
        const extra = mod[code] ?? mod.default;
        if (extra) Object.assign(out[code], extra);
    }
    return out;
}

/** English source strings are the keys; a missing translation falls back to the English text. */
const dictionaries = buildDictionaries();
const storageKey = 'locale';
const listeners = new Set<() => void>();
let current: Locale = detect();
if (typeof document !== 'undefined') document.documentElement.lang = htmlLangOf(current);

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

export function setLocale(locale: Locale) {
    current = locale;
    if (typeof window !== 'undefined') {
        window.localStorage.setItem(storageKey, locale);
        writeLocaleCookie(locale);
        document.documentElement.lang = htmlLangOf(locale);
    }
    listeners.forEach((listener) => listener());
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

    const exact = dictionaries[locale][text];
    if (exact !== undefined) return fill(exact, vars);

    return fill(text, vars);
}

export function useLocale(): Locale {
    return useSyncExternalStore(subscribe, getLocale, getLocale);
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

export function formatBytes(bytes: number): string {
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    if (bytes < 1024 * 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
    return `${(bytes / 1024 / 1024 / 1024).toFixed(2)} GB`;
}
