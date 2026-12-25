import { useSyncExternalStore } from 'react';

type TimezoneDef = {
    /** Compact label for the header switcher. */
    label: string;
    /** Label on Settings selects (usually the IANA name). */
    settingsLabel: string;
};

/**
 * Supported display/filter zones, keyed by IANA name. Must match
 * `clocktz.Supported` on the server (`go test ./tests/lint` checks it).
 */
export const timezoneCatalog = {
    UTC: { label: 'UTC', settingsLabel: 'UTC' },
    'Asia/Shanghai': { label: 'UTC+8', settingsLabel: 'Asia/Shanghai' },
} as const satisfies Record<string, TimezoneDef>;

export type Timezone = keyof typeof timezoneCatalog;

const timezoneIds = Object.keys(timezoneCatalog) as Timezone[];

export const timezoneOptions: { id: Timezone; label: string }[] = timezoneIds.map((id) => ({
    id,
    label: timezoneCatalog[id].label,
}));

/** Select options for Settings `default_timezone` (and similar). */
export const timezoneSelectOptions: { value: Timezone; label: string }[] = timezoneIds.map((id) => ({
    value: id,
    label: timezoneCatalog[id].settingsLabel,
}));

export function isTimezone(value: string | null | undefined): value is Timezone {
    return !!value && Object.hasOwn(timezoneCatalog, value);
}

/** Unknown names fall back to UTC, as on the server. */
export function coerceTimezone(value?: string | null): Timezone {
    return isTimezone(value) ? value : 'UTC';
}

const storageKey = 'timezone';
const listeners = new Set<() => void>();
let current: Timezone = detect();

function saved(): Timezone | null {
    if (typeof window === 'undefined') return null;
    const value = window.localStorage.getItem(storageKey);
    return isTimezone(value) ? value : null;
}

function detect(): Timezone {
    if (typeof window === 'undefined') return 'Asia/Shanghai';
    return saved() ?? (window.navigator.language.toLowerCase().startsWith('zh') ? 'Asia/Shanghai' : 'UTC');
}

function notify() {
    listeners.forEach((listener) => listener());
}

export function getTimezone(): Timezone {
    return current;
}

export function setTimezone(timezone: Timezone) {
    current = timezone;
    if (typeof window !== 'undefined') {
        window.localStorage.setItem(storageKey, timezone);
    }
    notify();
}

/**
 * Applies the workspace default for members who haven't picked a zone in the
 * switcher; it isn't saved, so a later default change still reaches them.
 */
export function adoptWorkspaceTimezone(value: string | null | undefined) {
    if (!isTimezone(value) || saved() || current === value) return;
    current = value;
    notify();
}

function subscribe(listener: () => void) {
    listeners.add(listener);
    return () => listeners.delete(listener);
}

let rendered: Timezone = 'UTC';

/** Like setRenderedLocale: the zone the server renders a page in; the browser's own takes over after hydration. */
export function setRenderedTimezone(value: string | null | undefined) {
    rendered = coerceTimezone(value);
}

export function useTimezone(): Timezone {
    return useSyncExternalStore(subscribe, getTimezone, () => rendered);
}

export function timezoneLabel(timezone: Timezone): string {
    return timezoneCatalog[timezone]?.label ?? timezone;
}

const wallFormatters = new Map<Timezone, Intl.DateTimeFormat>();

function wallFormatter(timezone: Timezone): Intl.DateTimeFormat {
    let formatter = wallFormatters.get(timezone);
    if (!formatter) {
        formatter = new Intl.DateTimeFormat('en-US', {
            timeZone: timezone,
            hourCycle: 'h23',
            year: 'numeric',
            month: '2-digit',
            day: '2-digit',
            hour: '2-digit',
            minute: '2-digit',
            second: '2-digit',
        });
        wallFormatters.set(timezone, formatter);
    }
    return formatter;
}

/** The wall clock in `timezone` at `instant`, read back as if it were UTC (ms, whole seconds). */
function wallClock(timezone: Timezone, instant: number): number {
    const parts: Record<string, number> = {};
    for (const part of wallFormatter(timezone).formatToParts(new Date(instant))) {
        parts[part.type] = Number(part.value);
    }
    return Date.UTC(parts.year, parts.month - 1, parts.day, parts.hour, parts.minute, parts.second);
}

function offsetAt(timezone: Timezone, instant: number): number {
    return wallClock(timezone, instant) - Math.floor(instant / 1000) * 1000;
}

/**
 * Interprets a local wall time (`YYYY-MM-DD` or `YYYY-MM-DDTHH:mm[:ss]`) in the
 * selected zone and returns the UTC ISO instant for DB queries.
 */
export function localInputToUTC(timezone: Timezone, local: string): string {
    const [date, time = ''] = local.split('T');
    const [year, month, day] = date.split('-').map(Number);
    const [hour = 0, minute = 0, second = 0] = time ? time.split(':').map(Number) : [];
    const wall = Date.UTC(year, month - 1, day, hour, minute, second);
    // The offset is read at a guess first, then at the result, so a wall time
    // near a DST switch picks up the offset in force at that moment.
    const guess = wall - offsetAt(timezone, wall);
    return new Date(wall - offsetAt(timezone, guess)).toISOString();
}

/** The reverse of `localInputToUTC`, to the minute: the `YYYY-MM-DDTHH:mm` an instant shows in the zone. */
export function utcToLocalInput(timezone: Timezone, instant: string): string {
    return new Date(wallClock(timezone, Date.parse(instant))).toISOString().slice(0, 16);
}

function addCalendarDay(day: string): string {
    const [year, month, date] = day.split('-').map(Number);
    return new Date(Date.UTC(year, month - 1, date + 1)).toISOString().slice(0, 10);
}

/**
 * Inclusive local calendar day → half-open `[from, to)` UTC ISO bounds for
 * filtering `created_at` (and similar) columns stored in UTC.
 */
export function dayRangeUTC(timezone: Timezone, day: string): { from: string; to: string } {
    return {
        from: localInputToUTC(timezone, day),
        to: localInputToUTC(timezone, addCalendarDay(day)),
    };
}

/**
 * The last local calendar day a deadline covers. The server stores a day's
 * deadline as the instant the next day starts, so step back a moment first.
 */
export function lastLocalDay(timezone: Timezone, deadline: string | null | undefined): string {
    if (!deadline) return '';
    return new Date(wallClock(timezone, new Date(deadline).getTime() - 1)).toISOString().slice(0, 10);
}
