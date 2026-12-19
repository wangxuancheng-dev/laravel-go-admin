import { CalendarIcon } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import type { DateRange } from 'react-day-picker';
import { enUS, zhCN } from 'react-day-picker/locale';

import { Button } from '@/components/ui/button';
import { Calendar } from '@/components/ui/calendar';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import {
    type DateTimeParts,
    formatDateTimeLocalValue,
    formatDateValue,
    pad2,
    parseDateTimeLocalValue,
    parseDateValue,
} from '@/lib/date-value';
import { intlOf, useLocale, useT, type Locale } from '@/lib/i18n';
import { cn } from '@/lib/utils';

/** String bounds for list filters and forms (`YYYY-MM-DD` or `YYYY-MM-DDTHH:mm`). */
export type DateRangeValue = { from: string; to: string };

const emptyValue = '__empty__';

const hours = Array.from({ length: 24 }, (_, i) => pad2(i));
const minutes = Array.from({ length: 60 }, (_, i) => pad2(i));

/** Compact Radix select for hour/minute — avoids Windows native <select> layout bugs. */
function TimeSelect({
    value,
    disabled,
    onChange,
    emptyLabel,
    options,
}: {
    value: string;
    disabled?: boolean;
    onChange: (value: string) => void;
    emptyLabel: string;
    options: string[];
}) {
    return (
        <Select
            value={value || emptyValue}
            disabled={disabled}
            onValueChange={(next) => onChange(next === emptyValue ? '' : next)}
        >
            <SelectTrigger className="h-8 w-[4.5rem] shrink-0 gap-1 border-zinc-300 bg-white px-2 font-medium text-zinc-900 shadow-sm dark:border-zinc-600 dark:bg-zinc-950 dark:text-zinc-50">
                <SelectValue placeholder={emptyLabel} />
            </SelectTrigger>
            {/* Above the parent Popover (z-50), same as calendar month/year. */}
            <SelectContent position="popper" className="z-[100] max-h-56 min-w-[4.5rem]">
                <SelectItem value={emptyValue}>{emptyLabel}</SelectItem>
                {options.map((option) => (
                    <SelectItem key={option} value={option}>
                        {option}
                    </SelectItem>
                ))}
            </SelectContent>
        </Select>
    );
}

const dayPickerByLocale: Partial<Record<Locale, typeof enUS>> = { zh: zhCN };

function dayPickerLocale(locale: Locale) {
    return dayPickerByLocale[locale] ?? enUS;
}

function displayDate(locale: Locale, date: Date): string {
    return date.toLocaleDateString(intlOf(locale), {
        year: 'numeric',
        month: 'short',
        day: 'numeric',
    });
}

type DatePickerProps = {
    id?: string;
    value: string;
    onChange: (value: string) => void;
    disabled?: boolean;
    required?: boolean;
    className?: string;
    placeholder?: string;
    'aria-invalid'?: boolean;
};

/** Input-styled date control with a localized calendar popover. Value: YYYY-MM-DD. */
export function DatePicker({
    id,
    value,
    onChange,
    disabled,
    required,
    className,
    placeholder,
    ...rest
}: DatePickerProps) {
    const t = useT();
    const locale = useLocale();
    const [open, setOpen] = useState(false);
    const selected = useMemo(() => parseDateValue(value), [value]);
    const now = new Date();
    const startMonth = new Date(now.getFullYear() - 20, 0);
    const endMonth = new Date(now.getFullYear() + 20, 11);

    return (
        <Popover open={open} onOpenChange={setOpen}>
            <PopoverTrigger asChild>
                <Button
                    id={id}
                    type="button"
                    variant="outline"
                    disabled={disabled}
                    aria-invalid={rest['aria-invalid']}
                    aria-required={required || undefined}
                    className={cn(
                        'h-9 w-full min-w-[11rem] justify-start px-3 font-normal whitespace-nowrap shadow-sm',
                        !selected && 'text-zinc-400 dark:text-zinc-500',
                        className,
                    )}
                >
                    <CalendarIcon className="h-4 w-4 shrink-0 text-zinc-500 dark:text-zinc-400" />
                    {selected ? displayDate(locale, selected) : (placeholder ?? t('Pick a date'))}
                </Button>
            </PopoverTrigger>
            <PopoverContent
                className="w-auto p-0"
                onOpenAutoFocus={(event) => event.preventDefault()}
                onInteractOutside={(event) => {
                    const target = event.target as HTMLElement | null;
                    if (target?.closest('[role="listbox"]')) {
                        event.preventDefault();
                    }
                }}
            >
                <Calendar
                    mode="single"
                    locale={dayPickerLocale(locale)}
                    captionLayout="dropdown"
                    startMonth={startMonth}
                    endMonth={endMonth}
                    selected={selected}
                    defaultMonth={selected}
                    onSelect={(date) => {
                        onChange(date ? formatDateValue(date) : '');
                        if (date) setOpen(false);
                    }}
                />
                {!required ? (
                    <div className="border-t border-zinc-100 p-2 dark:border-zinc-800">
                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            className="w-full"
                            onClick={() => {
                                onChange('');
                                setOpen(false);
                            }}
                        >
                            {t('Clear')}
                        </Button>
                    </div>
                ) : null}
            </PopoverContent>
        </Popover>
    );
}

type DateTimePickerProps = DatePickerProps;

/** Input-styled datetime control. Value: YYYY-MM-DDTHH:mm. */
export function DateTimePicker({
    id,
    value,
    onChange,
    disabled,
    required,
    className,
    placeholder,
    ...rest
}: DateTimePickerProps) {
    const t = useT();
    const locale = useLocale();
    const [open, setOpen] = useState(false);
    // Parts draft while open: hour/minute stay editable before a day is picked.
    const [draft, setDraft] = useState<DateTimeParts>(() => parseDateTimeLocalValue(value));
    useEffect(() => {
        if (!open) setDraft(parseDateTimeLocalValue(value));
    }, [value, open]);
    const parts = open ? draft : parseDateTimeLocalValue(value);
    const now = new Date();
    const startMonth = new Date(now.getFullYear() - 20, 0);
    const endMonth = new Date(now.getFullYear() + 20, 11);
    const emptyLabel = required ? t('Select') : '—';

    const label = parts.date
        ? `${displayDate(locale, parts.date)} ${parts.hour || '--'}:${parts.minute || '--'}`
        : (placeholder ?? t('Pick a date'));

    function patchDraft(next: Partial<DateTimeParts>) {
        setDraft((current) => ({ ...current, ...next }));
    }

    function commitOpen(next: boolean) {
        if (next) {
            setDraft(parseDateTimeLocalValue(value));
            setOpen(true);
            return;
        }
        const committed = draft.date
            ? formatDateTimeLocalValue(draft.date, draft.hour || '00', draft.minute || '00')
            : '';
        if (committed !== value) onChange(committed);
        setOpen(false);
    }

    return (
        <Popover open={open} onOpenChange={commitOpen}>
            <PopoverTrigger asChild>
                <Button
                    id={id}
                    type="button"
                    variant="outline"
                    disabled={disabled}
                    aria-invalid={rest['aria-invalid']}
                    aria-required={required || undefined}
                    className={cn(
                        'h-9 w-full min-w-[12.5rem] justify-start px-3 font-normal whitespace-nowrap shadow-sm',
                        !parts.date && 'text-zinc-400 dark:text-zinc-500',
                        className,
                    )}
                >
                    <CalendarIcon className="h-4 w-4 shrink-0 text-zinc-500 dark:text-zinc-400" />
                    {label}
                </Button>
            </PopoverTrigger>
            <PopoverContent
                className="w-auto p-0"
                onOpenAutoFocus={(event) => event.preventDefault()}
                onInteractOutside={(event) => {
                    // Keep the calendar open while choosing hour/minute from the portaled Select.
                    const target = event.target as HTMLElement | null;
                    if (target?.closest('[role="listbox"]')) {
                        event.preventDefault();
                    }
                }}
            >
                <Calendar
                    mode="single"
                    locale={dayPickerLocale(locale)}
                    captionLayout="dropdown"
                    startMonth={startMonth}
                    endMonth={endMonth}
                    selected={parts.date}
                    defaultMonth={parts.date}
                    onSelect={(date) =>
                        patchDraft({
                            date,
                            hour: parts.hour || '00',
                            minute: parts.minute || '00',
                        })
                    }
                />
                <div className="flex items-center gap-2 border-t border-zinc-100 px-3 py-2 dark:border-zinc-800">
                    <label className="flex items-center gap-1.5 text-xs font-medium text-zinc-700 dark:text-zinc-200">
                        <span className="shrink-0">{t('Hour')}</span>
                        <TimeSelect
                            value={parts.hour}
                            disabled={disabled}
                            emptyLabel={emptyLabel}
                            options={hours}
                            onChange={(hour) => patchDraft({ hour: hour || '00', minute: parts.minute || '00' })}
                        />
                    </label>
                    <span className="text-zinc-500 dark:text-zinc-400">:</span>
                    <label className="flex items-center gap-1.5 text-xs font-medium text-zinc-700 dark:text-zinc-200">
                        <span className="shrink-0">{t('Minute')}</span>
                        <TimeSelect
                            value={parts.minute}
                            disabled={disabled}
                            emptyLabel={emptyLabel}
                            options={minutes}
                            onChange={(minute) => patchDraft({ minute: minute || '00', hour: parts.hour || '00' })}
                        />
                    </label>
                    {!required ? (
                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            className="ml-auto"
                            onClick={() => {
                                setDraft({ date: undefined, hour: '', minute: '' });
                                onChange('');
                                setOpen(false);
                            }}
                        >
                            {t('Clear')}
                        </Button>
                    ) : null}
                </div>
            </PopoverContent>
        </Popover>
    );
}

type DateRangePickerProps = {
    id?: string;
    from: string;
    to: string;
    onChange: (value: DateRangeValue) => void;
    disabled?: boolean;
    required?: boolean;
    className?: string;
    placeholder?: string;
    'aria-invalid'?: boolean;
};

function monthWindow() {
    const now = new Date();
    return {
        startMonth: new Date(now.getFullYear() - 20, 0),
        endMonth: new Date(now.getFullYear() + 20, 11),
    };
}

function rangeFromDates(from: string, to: string): DateRange | undefined {
    const start = parseDateValue(from);
    const end = parseDateValue(to);
    if (!start && !end) return undefined;
    return { from: start, to: end };
}

function formatRangeBound(date: Date, time?: string, omitYear = false): string {
    const day = omitYear ? `${pad2(date.getMonth() + 1)}-${pad2(date.getDate())}` : formatDateValue(date);
    return time ? `${day} ${time}` : day;
}

/** Compact bounds for filter triggers — drop the end year when it matches the start. */
function displayRange(from?: Date, to?: Date, fromTime?: string, toTime?: string): string | null {
    if (!from && !to) return null;
    const sameYear = !!from && !!to && from.getFullYear() === to.getFullYear();
    const left = from ? formatRangeBound(from, fromTime) : '…';
    const right = to ? formatRangeBound(to, toTime, sameYear) : '…';
    return `${left} – ${right}`;
}

function RangeTriggerLabel({ children }: { children: string }) {
    return <span className="min-w-0 truncate">{children}</span>;
}

function sameDay(a?: Date, b?: Date) {
    return !!a && !!b && formatDateValue(a) === formatDateValue(b);
}

/** Input-styled date range control. Values: YYYY-MM-DD. */
export function DateRangePicker({
    id,
    from,
    to,
    onChange,
    disabled,
    required,
    className,
    placeholder,
    ...rest
}: DateRangePickerProps) {
    const t = useT();
    const locale = useLocale();
    const [open, setOpen] = useState(false);
    const [draft, setDraft] = useState<DateRange | undefined>(() => rangeFromDates(from, to));
    useEffect(() => {
        if (!open) setDraft(rangeFromDates(from, to));
    }, [from, to, open]);
    const selected = open ? draft : rangeFromDates(from, to);
    const { startMonth, endMonth } = monthWindow();
    const label = displayRange(selected?.from, selected?.to) ?? placeholder ?? t('Pick a date range');

    function commitOpen(next: boolean) {
        if (next) {
            setDraft(rangeFromDates(from, to));
            setOpen(true);
            return;
        }
        const nextFrom = selected?.from ? formatDateValue(selected.from) : '';
        const nextTo = selected?.to ? formatDateValue(selected.to) : '';
        if (nextFrom !== from || nextTo !== to) onChange({ from: nextFrom, to: nextTo });
        setOpen(false);
    }

    return (
        <Popover open={open} onOpenChange={commitOpen}>
            <PopoverTrigger asChild>
                <Button
                    id={id}
                    type="button"
                    variant="outline"
                    disabled={disabled}
                    title={label}
                    aria-invalid={rest['aria-invalid']}
                    aria-required={required || undefined}
                    className={cn(
                        'h-9 w-full min-w-0 max-w-full justify-start gap-2 overflow-hidden px-3 font-normal shadow-sm',
                        !selected?.from && !selected?.to && 'text-zinc-400 dark:text-zinc-500',
                        className,
                    )}
                >
                    <CalendarIcon className="h-4 w-4 shrink-0 text-zinc-500 dark:text-zinc-400" />
                    <RangeTriggerLabel>{label}</RangeTriggerLabel>
                </Button>
            </PopoverTrigger>
            <PopoverContent
                className="w-auto p-0"
                align="start"
                onOpenAutoFocus={(event) => event.preventDefault()}
                onInteractOutside={(event) => {
                    const target = event.target as HTMLElement | null;
                    if (target?.closest('[role="listbox"]')) event.preventDefault();
                }}
            >
                <Calendar
                    mode="range"
                    numberOfMonths={2}
                    locale={dayPickerLocale(locale)}
                    captionLayout="dropdown"
                    startMonth={startMonth}
                    endMonth={endMonth}
                    selected={selected}
                    defaultMonth={selected?.from ?? selected?.to}
                    onSelect={setDraft}
                />
                {!required ? (
                    <div className="border-t border-zinc-100 p-2 dark:border-zinc-800">
                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            className="w-full"
                            onClick={() => {
                                setDraft(undefined);
                                onChange({ from: '', to: '' });
                                setOpen(false);
                            }}
                        >
                            {t('Clear')}
                        </Button>
                    </div>
                ) : null}
            </PopoverContent>
        </Popover>
    );
}

type DateTimeRangeDraft = {
    range: DateRange | undefined;
    fromHour: string;
    fromMinute: string;
    toHour: string;
    toMinute: string;
};

function draftFromValues(from: string, to: string): DateTimeRangeDraft {
    const start = parseDateTimeLocalValue(from);
    const end = parseDateTimeLocalValue(to);
    return {
        range: start.date || end.date ? { from: start.date, to: end.date } : undefined,
        fromHour: start.hour,
        fromMinute: start.minute,
        toHour: end.hour,
        toMinute: end.minute,
    };
}

function commitDateTimeRange(draft: DateTimeRangeDraft): DateRangeValue {
    const from = draft.range?.from
        ? formatDateTimeLocalValue(draft.range.from, draft.fromHour || '00', draft.fromMinute || '00')
        : '';
    const to = draft.range?.to
        ? formatDateTimeLocalValue(draft.range.to, draft.toHour || '00', draft.toMinute || '00')
        : '';
    return { from, to };
}

/** Input-styled datetime range control. Values: YYYY-MM-DDTHH:mm. */
export function DateTimeRangePicker({
    id,
    from,
    to,
    onChange,
    disabled,
    required,
    className,
    placeholder,
    ...rest
}: DateRangePickerProps) {
    const t = useT();
    const locale = useLocale();
    const [open, setOpen] = useState(false);
    const [draft, setDraft] = useState<DateTimeRangeDraft>(() => draftFromValues(from, to));
    useEffect(() => {
        if (!open) setDraft(draftFromValues(from, to));
    }, [from, to, open]);
    const parts = open ? draft : draftFromValues(from, to);
    const { startMonth, endMonth } = monthWindow();
    const emptyLabel = required ? t('Select') : '—';
    const fromTime = parts.range?.from ? `${parts.fromHour || '00'}:${parts.fromMinute || '00'}` : undefined;
    const toTime = parts.range?.to ? `${parts.toHour || '00'}:${parts.toMinute || '00'}` : undefined;
    const label =
        displayRange(parts.range?.from, parts.range?.to, fromTime, toTime) ?? placeholder ?? t('Pick a date range');

    function patch(next: Partial<DateTimeRangeDraft>) {
        setDraft((current) => ({ ...current, ...next }));
    }

    function commitOpen(next: boolean) {
        if (next) {
            setDraft(draftFromValues(from, to));
            setOpen(true);
            return;
        }
        const committed = commitDateTimeRange(draft);
        if (committed.from !== from || committed.to !== to) onChange(committed);
        setOpen(false);
    }

    return (
        <Popover open={open} onOpenChange={commitOpen}>
            <PopoverTrigger asChild>
                <Button
                    id={id}
                    type="button"
                    variant="outline"
                    disabled={disabled}
                    title={label}
                    aria-invalid={rest['aria-invalid']}
                    aria-required={required || undefined}
                    className={cn(
                        'h-9 w-full min-w-0 max-w-full justify-start gap-2 overflow-hidden px-3 font-normal shadow-sm',
                        !parts.range?.from && !parts.range?.to && 'text-zinc-400 dark:text-zinc-500',
                        className,
                    )}
                >
                    <CalendarIcon className="h-4 w-4 shrink-0 text-zinc-500 dark:text-zinc-400" />
                    <RangeTriggerLabel>{label}</RangeTriggerLabel>
                </Button>
            </PopoverTrigger>
            <PopoverContent
                className="w-auto p-0"
                align="start"
                onOpenAutoFocus={(event) => event.preventDefault()}
                onInteractOutside={(event) => {
                    const target = event.target as HTMLElement | null;
                    if (target?.closest('[role="listbox"]')) event.preventDefault();
                }}
            >
                <Calendar
                    mode="range"
                    numberOfMonths={2}
                    locale={dayPickerLocale(locale)}
                    captionLayout="dropdown"
                    startMonth={startMonth}
                    endMonth={endMonth}
                    selected={parts.range}
                    defaultMonth={parts.range?.from ?? parts.range?.to}
                    onSelect={(range) => {
                        const same = sameDay(range?.from, range?.to);
                        setDraft({
                            range,
                            fromHour: range?.from ? parts.fromHour || '00' : '',
                            fromMinute: range?.from ? parts.fromMinute || '00' : '',
                            toHour: range?.to ? parts.toHour || (same ? '23' : '00') : '',
                            toMinute: range?.to ? parts.toMinute || (same ? '59' : '00') : '',
                        });
                    }}
                />
                <div className="space-y-2 border-t border-zinc-100 px-3 py-2 dark:border-zinc-800">
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
                        <span className="min-w-[4.5rem] shrink-0 whitespace-nowrap text-xs font-medium text-zinc-500 dark:text-zinc-400">
                            {t('From')}
                        </span>
                        <label className="flex items-center gap-1.5 text-xs font-medium text-zinc-700 dark:text-zinc-200">
                            <span className="sr-only">{t('Hour')}</span>
                            <TimeSelect
                                value={parts.fromHour}
                                disabled={disabled || !parts.range?.from}
                                emptyLabel={emptyLabel}
                                options={hours}
                                onChange={(hour) =>
                                    patch({ fromHour: hour || '00', fromMinute: parts.fromMinute || '00' })
                                }
                            />
                        </label>
                        <span className="text-zinc-500 dark:text-zinc-400">:</span>
                        <label className="flex items-center gap-1.5 text-xs font-medium text-zinc-700 dark:text-zinc-200">
                            <span className="sr-only">{t('Minute')}</span>
                            <TimeSelect
                                value={parts.fromMinute}
                                disabled={disabled || !parts.range?.from}
                                emptyLabel={emptyLabel}
                                options={minutes}
                                onChange={(minute) =>
                                    patch({ fromMinute: minute || '00', fromHour: parts.fromHour || '00' })
                                }
                            />
                        </label>
                    </div>
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
                        <span className="min-w-[4.5rem] shrink-0 whitespace-nowrap text-xs font-medium text-zinc-500 dark:text-zinc-400">
                            {t('To')}
                        </span>
                        <label className="flex items-center gap-1.5 text-xs font-medium text-zinc-700 dark:text-zinc-200">
                            <span className="sr-only">{t('Hour')}</span>
                            <TimeSelect
                                value={parts.toHour}
                                disabled={disabled || !parts.range?.to}
                                emptyLabel={emptyLabel}
                                options={hours}
                                onChange={(hour) => patch({ toHour: hour || '00', toMinute: parts.toMinute || '00' })}
                            />
                        </label>
                        <span className="text-zinc-500 dark:text-zinc-400">:</span>
                        <label className="flex items-center gap-1.5 text-xs font-medium text-zinc-700 dark:text-zinc-200">
                            <span className="sr-only">{t('Minute')}</span>
                            <TimeSelect
                                value={parts.toMinute}
                                disabled={disabled || !parts.range?.to}
                                emptyLabel={emptyLabel}
                                options={minutes}
                                onChange={(minute) => patch({ toMinute: minute || '00', toHour: parts.toHour || '00' })}
                            />
                        </label>
                        {!required ? (
                            <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                className="ml-auto"
                                onClick={() => {
                                    setDraft({
                                        range: undefined,
                                        fromHour: '',
                                        fromMinute: '',
                                        toHour: '',
                                        toMinute: '',
                                    });
                                    onChange({ from: '', to: '' });
                                    setOpen(false);
                                }}
                            >
                                {t('Clear')}
                            </Button>
                        ) : null}
                    </div>
                </div>
            </PopoverContent>
        </Popover>
    );
}
