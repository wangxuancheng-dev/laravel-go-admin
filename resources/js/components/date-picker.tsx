import { CalendarIcon } from 'lucide-react';
import { useMemo, useState } from 'react';
import { enUS, zhCN } from 'react-day-picker/locale';

import { Button } from '@/components/ui/button';
import { Calendar } from '@/components/ui/calendar';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import {
    formatDateTimeLocalValue,
    formatDateValue,
    pad2,
    parseDateTimeLocalValue,
    parseDateValue,
} from '@/lib/date-value';
import { intlOf, useLocale, useT, type Locale } from '@/lib/i18n';
import { cn } from '@/lib/utils';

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
            <SelectTrigger className="h-8 w-[4.5rem] shrink-0 gap-1 px-2 shadow-none">
                <SelectValue placeholder={emptyLabel} />
            </SelectTrigger>
            <SelectContent position="popper" className="max-h-56 min-w-[4.5rem]">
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
    const parts = useMemo(() => parseDateTimeLocalValue(value), [value]);
    const now = new Date();
    const startMonth = new Date(now.getFullYear() - 20, 0);
    const endMonth = new Date(now.getFullYear() + 20, 11);
    const emptyLabel = required ? t('Select') : '—';

    const label = parts.date
        ? `${displayDate(locale, parts.date)} ${parts.hour || '--'}:${parts.minute || '--'}`
        : (placeholder ?? t('Pick a date'));

    function emit(date: Date | undefined, hour: string, minute: string) {
        onChange(formatDateTimeLocalValue(date, hour, minute));
    }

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
                    onSelect={(date) => {
                        const hour = parts.hour || '00';
                        const minute = parts.minute || '00';
                        emit(date, hour, minute);
                    }}
                />
                <div className="flex items-center gap-2 border-t border-zinc-100 px-3 py-2 dark:border-zinc-800">
                    <label className="flex items-center gap-1.5 text-xs text-zinc-500 dark:text-zinc-400">
                        <span className="shrink-0">{t('Hour')}</span>
                        <TimeSelect
                            value={parts.hour}
                            disabled={disabled || !parts.date}
                            emptyLabel={emptyLabel}
                            options={hours}
                            onChange={(hour) => emit(parts.date, hour, parts.minute || '00')}
                        />
                    </label>
                    <span className="text-zinc-400 dark:text-zinc-500">:</span>
                    <label className="flex items-center gap-1.5 text-xs text-zinc-500 dark:text-zinc-400">
                        <span className="shrink-0">{t('Minute')}</span>
                        <TimeSelect
                            value={parts.minute}
                            disabled={disabled || !parts.date}
                            emptyLabel={emptyLabel}
                            options={minutes}
                            onChange={(minute) => emit(parts.date, parts.hour || '00', minute)}
                        />
                    </label>
                    {!required ? (
                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            className="ml-auto"
                            onClick={() => {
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
