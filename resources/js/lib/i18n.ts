import { useCallback, useSyncExternalStore } from 'react';

import { zh } from '@/lib/locales/zh';
import { type Timezone, useTimezone } from '@/lib/timezone';

export type Locale = 'en' | 'zh';
export type Vars = Record<string, string | number>;
export type Translate = (text: string, vars?: Vars) => string;

type ModuleLocale = { zh?: Record<string, string> };

// Plugins keep their strings beside their Go code, in modules/<module>/zh.ts, so
// removing a plugin's directory removes them too.
const moduleLocales = Object.values(import.meta.glob<ModuleLocale>('/modules/*/zh.ts', { eager: true }));

/** English source strings are the keys; a missing translation falls back to the English text. */
const dictionaries: Record<Locale, Record<string, string>> = {
    en: {},
    zh: Object.assign({}, zh, ...moduleLocales.map((locale) => locale.zh)),
};
const storageKey = 'locale';
const listeners = new Set<() => void>();
let current: Locale = detect();
if (typeof document !== 'undefined') document.documentElement.lang = current === 'zh' ? 'zh-CN' : 'en';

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
    if (typeof window === 'undefined') return 'zh';
    const saved = window.localStorage.getItem(storageKey);
    if (saved === 'en' || saved === 'zh') {
        writeLocaleCookie(saved);
        return saved;
    }
    const cookie = readCookie('locale');
    if (cookie === 'en' || cookie === 'zh') return cookie;
    const locale = window.navigator.language.toLowerCase().startsWith('zh') ? 'zh' : 'en';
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
        document.documentElement.lang = locale === 'zh' ? 'zh-CN' : 'en';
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

    // No translation yet → English source (the key).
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
    return new Date(value).toLocaleString(locale === 'zh' ? 'zh-CN' : 'en-US', {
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
    const format = new Intl.RelativeTimeFormat(locale === 'zh' ? 'zh-CN' : 'en-US', { numeric: 'auto' });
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
