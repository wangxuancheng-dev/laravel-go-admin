import { useSyncExternalStore } from 'react';

/** Supported display/filter zones. Values are IANA names; Asia/Shanghai is fixed UTC+8. */
export type Timezone = 'UTC' | 'Asia/Shanghai';

type TimezoneDef = {
    id: Timezone;
    /** Compact label for the header switcher. */
    label: string;
    /** Label on Settings selects (usually the IANA name). */
    settingsLabel: string;
};

/**
 * Single registry for display + workspace default timezones. Add a row here
 * when supporting another fixed-offset zone.
 */
export const timezoneCatalog: Record<Timezone, TimezoneDef> = {
    UTC: { id: 'UTC', label: 'UTC', settingsLabel: 'UTC' },
    'Asia/Shanghai': { id: 'Asia/Shanghai', label: 'UTC+8', settingsLabel: 'Asia/Shanghai' },
};

export const timezoneOptions: { id: Timezone; label: string }[] = (Object.values(timezoneCatalog) as TimezoneDef[]).map(
    (def) => ({ id: def.id, label: def.label }),
);

/** Select options for Settings `default_timezone` (and similar). */
export const timezoneSelectOptions: { value: Timezone; label: string }[] = (
    Object.values(timezoneCatalog) as TimezoneDef[]
).map((def) => ({ value: def.id, label: def.settingsLabel }));

export const defaultTimezone: Timezone = 'Asia/Shanghai';

export function isTimezone(value: string | null | undefined): value is Timezone {
    return !!value && value in timezoneCatalog;
}

export function coerceTimezone(value?: string): Timezone {
    return isTimezone(value) ? value : 'UTC';
}

const storageKey = 'timezone';
const listeners = new Set<() => void>();
let current: Timezone = detect();

function detect(): Timezone {
    if (typeof window === 'undefined') return defaultTimezone;
    const saved = window.localStorage.getItem(storageKey);
    if (isTimezone(saved)) return saved;
    return window.navigator.language.toLowerCase().startsWith('zh') ? defaultTimezone : 'UTC';
}

export function getTimezone(): Timezone {
    return current;
}

export function setTimezone(timezone: Timezone) {
    current = timezone;
    if (typeof window !== 'undefined') {
        window.localStorage.setItem(storageKey, timezone);
    }
    listeners.forEach((listener) => listener());
}

function subscribe(listener: () => void) {
    listeners.add(listener);
    return () => listeners.delete(listener);
}

export function useTimezone(): Timezone {
    return useSyncExternalStore(subscribe, getTimezone, getTimezone);
}

export function timezoneLabel(timezone: Timezone): string {
    return timezoneCatalog[timezone]?.label ?? timezone;
}

/** Fixed offset suffix for the two supported zones (Shanghai has no DST). */
function offsetSuffix(timezone: Timezone): string {
    return timezone === 'UTC' ? 'Z' : '+08:00';
}

/**
 * Interprets a local wall time (`YYYY-MM-DD` or `YYYY-MM-DDTHH:mm[:ss]`) in the
 * selected zone and returns the UTC ISO instant for DB queries.
 */
export function localInputToUTC(timezone: Timezone, local: string): string {
    const normalized = local.includes('T') ? local : `${local}T00:00:00`;
    const withSeconds = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(normalized) ? `${normalized}:00` : normalized;
    return new Date(`${withSeconds}${offsetSuffix(timezone)}`).toISOString();
}

function addCalendarDay(day: string): string {
    const [year, month, date] = day.split('-').map(Number);
    const next = new Date(Date.UTC(year, month - 1, date + 1));
    const y = next.getUTCFullYear();
    const m = String(next.getUTCMonth() + 1).padStart(2, '0');
    const d = String(next.getUTCDate()).padStart(2, '0');
    return `${y}-${m}-${d}`;
}

/**
 * Inclusive local calendar day → half-open `[from, to)` UTC ISO bounds for
 * filtering `created_at` (and similar) columns stored in UTC.
 */
export function dayRangeUTC(timezone: Timezone, day: string): { from: string; to: string } {
    return {
        from: localInputToUTC(timezone, `${day}T00:00:00`),
        to: localInputToUTC(timezone, `${addCalendarDay(day)}T00:00:00`),
    };
}

/**
 * The last local calendar day a deadline covers. The server stores a day's
 * deadline as the instant the next day starts, so step back a moment first.
 */
export function lastLocalDay(timezone: Timezone, deadline: string | null | undefined): string {
    if (!deadline) return '';
    const shifted = new Date(new Date(deadline).getTime() - 1 + (timezone === 'UTC' ? 0 : 8 * 3600_000));
    return shifted.toISOString().slice(0, 10);
}
