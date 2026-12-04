/** Parse a YYYY-MM-DD value into a local Date. */
export function parseDateValue(value: string): Date | undefined {
    const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value.trim());
    if (!match) return undefined;
    const date = new Date(Number(match[1]), Number(match[2]) - 1, Number(match[3]));
    return Number.isNaN(date.getTime()) ? undefined : date;
}

/** Format a local Date as YYYY-MM-DD. */
export function formatDateValue(date: Date): string {
    const y = date.getFullYear();
    const m = String(date.getMonth() + 1).padStart(2, '0');
    const d = String(date.getDate()).padStart(2, '0');
    return `${y}-${m}-${d}`;
}

export type DateTimeParts = { date?: Date; hour: string; minute: string };

/** Parse YYYY-MM-DDTHH:mm into local parts. */
export function parseDateTimeLocalValue(value: string): DateTimeParts {
    const match = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})/.exec(value.trim());
    if (!match) return { date: undefined, hour: '', minute: '' };
    const date = new Date(Number(match[1]), Number(match[2]) - 1, Number(match[3]));
    if (Number.isNaN(date.getTime())) return { date: undefined, hour: '', minute: '' };
    return { date, hour: match[4], minute: match[5] };
}

/** Join local parts into YYYY-MM-DDTHH:mm. */
export function formatDateTimeLocalValue(date: Date | undefined, hour: string, minute: string): string {
    if (!date || hour === '' || minute === '') return '';
    return `${formatDateValue(date)}T${hour}:${minute}`;
}

export function pad2(n: number): string {
    return String(n).padStart(2, '0');
}
