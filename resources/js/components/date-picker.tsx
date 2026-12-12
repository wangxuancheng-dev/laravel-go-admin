import { CalendarIcon } from 'lucide-react';
import { useMemo, useState } from 'react';
import { enUS, zhCN } from 'react-day-picker/locale';

import { Button } from '@/components/ui/button';
import { Calendar } from '@/components/ui/calendar';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import {
    formatDateTimeLocalValue,
    formatDateValue,
    pad2,
    parseDateTimeLocalValue,
    parseDateValue,
} from '@/lib/date-value';
import { intlOf, useLocale, useT, type Locale } from '@/lib/i18n';
import { cn } from '@/lib/utils';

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
                        'h-9 w-full justify-start px-3 font-normal shadow-sm',
                        !selected && 'text-zinc-400 dark:text-zinc-500',
                        className,
                    )}
                >
                    <CalendarIcon className="h-4 w-4 text-zinc-500 dark:text-zinc-400" />
                    {selected ? displayDate(locale, selected) : (placeholder ?? t('Pick a date'))}
                </Button>
            </PopoverTrigger>
            <PopoverContent className="w-auto p-0">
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
                    <div className="border-t border-zinc-100 dark:border-zinc-800 p-2">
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
                        'h-9 w-full justify-start px-3 font-normal shadow-sm',
                        !parts.date && 'text-zinc-400 dark:text-zinc-500',
                        className,
                    )}
                >
                    <CalendarIcon className="h-4 w-4 text-zinc-500 dark:text-zinc-400" />
                    {label}
                </Button>
            </PopoverTrigger>
            <PopoverContent className="w-auto p-0">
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
                <div className="flex items-center gap-2 border-t border-zinc-100 dark:border-zinc-800 px-3 py-2">
                    <label className="flex items-center gap-1 text-xs text-zinc-500 dark:text-zinc-400">
                        <span>{t('Hour')}</span>
                        <select
                            className="h-8 rounded-md border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900 px-1 text-sm"
                            value={parts.hour}
                            disabled={disabled || !parts.date}
                            onChange={(e) => emit(parts.date, e.target.value, parts.minute || '00')}
                        >
                            <option value="">{required ? t('Select') : '—'}</option>
                            {Array.from({ length: 24 }, (_, i) => {
                                const hour = pad2(i);
                                return (
                                    <option key={hour} value={hour}>
                                        {hour}
                                    </option>
                                );
                            })}
                        </select>
                    </label>
                    <span className="text-zinc-400 dark:text-zinc-500">:</span>
                    <label className="flex items-center gap-1 text-xs text-zinc-500 dark:text-zinc-400">
                        <span>{t('Minute')}</span>
                        <select
                            className="h-8 rounded-md border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900 px-1 text-sm"
                            value={parts.minute}
                            disabled={disabled || !parts.date}
                            onChange={(e) => emit(parts.date, parts.hour || '00', e.target.value)}
                        >
                            <option value="">{required ? t('Select') : '—'}</option>
                            {Array.from({ length: 60 }, (_, i) => {
                                const minute = pad2(i);
                                return (
                                    <option key={minute} value={minute}>
                                        {minute}
                                    </option>
                                );
                            })}
                        </select>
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
