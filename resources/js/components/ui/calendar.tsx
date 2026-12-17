import { ChevronDown, ChevronLeft, ChevronRight } from 'lucide-react';
import * as React from 'react';
import { DayPicker, getDefaultClassNames, type DayButton, type DropdownProps } from 'react-day-picker';

import { Button, buttonVariants } from '@/components/ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { cn } from '@/lib/utils';

export type CalendarProps = React.ComponentProps<typeof DayPicker>;

/** Month/year caption control — Radix Select instead of the native <select>. */
function CalendarDropdown({ value, onChange, options, 'aria-label': ariaLabel }: DropdownProps) {
    const selected = value?.toString() ?? '';

    return (
        <Select
            value={selected}
            onValueChange={(next) => {
                onChange?.({
                    target: { value: next },
                } as React.ChangeEvent<HTMLSelectElement>);
            }}
        >
            <SelectTrigger aria-label={ariaLabel} className="h-8 w-auto min-w-[4.5rem] gap-1 px-2 shadow-none">
                <SelectValue />
            </SelectTrigger>
            <SelectContent className="z-[100] max-h-56 min-w-[var(--radix-select-trigger-width)]">
                {options?.map((option) => (
                    <SelectItem key={option.value} value={String(option.value)} disabled={option.disabled}>
                        {option.label}
                    </SelectItem>
                ))}
            </SelectContent>
        </Select>
    );
}

export function Calendar({
    className,
    classNames,
    showOutsideDays = true,
    captionLayout = 'label',
    components,
    ...props
}: CalendarProps) {
    const defaults = getDefaultClassNames();

    return (
        <DayPicker
            showOutsideDays={showOutsideDays}
            captionLayout={captionLayout}
            className={cn('group/calendar bg-white p-3 [--cell-size:2.25rem] dark:bg-zinc-900', className)}
            classNames={{
                root: cn('w-fit', defaults.root),
                months: cn('relative flex flex-col gap-4 md:flex-row', defaults.months),
                month: cn('flex w-full flex-col gap-4', defaults.month),
                // Nav spans the full caption; ignore pointer events so month/year Selects stay clickable.
                nav: cn(
                    'pointer-events-none absolute inset-x-0 top-0 flex w-full items-center justify-between',
                    defaults.nav,
                ),
                button_previous: cn(
                    buttonVariants({ variant: 'ghost' }),
                    'pointer-events-auto h-8 w-8 p-0 aria-disabled:opacity-50',
                    defaults.button_previous,
                ),
                button_next: cn(
                    buttonVariants({ variant: 'ghost' }),
                    'pointer-events-auto h-8 w-8 p-0 aria-disabled:opacity-50',
                    defaults.button_next,
                ),
                month_caption: cn('flex h-8 w-full items-center justify-center px-8', defaults.month_caption),
                dropdowns: cn('flex h-8 items-center justify-center gap-1.5 text-sm font-medium', defaults.dropdowns),
                dropdown_root: cn(defaults.dropdown_root, 'relative'),
                dropdown: cn(defaults.dropdown),
                caption_label: cn(defaults.caption_label, 'text-sm font-medium'),
                month_grid: cn('w-full border-collapse', defaults.month_grid),
                weekdays: cn('flex', defaults.weekdays),
                weekday: cn(
                    'w-8 flex-1 text-center text-[0.8rem] font-normal text-zinc-500 dark:text-zinc-400',
                    defaults.weekday,
                ),
                week: cn('mt-2 flex w-full', defaults.week),
                day: cn('relative h-8 w-8 p-0 text-center text-sm', defaults.day),
                range_start: cn('rounded-l-md bg-primary/15 dark:bg-primary/25', defaults.range_start),
                range_middle: cn('rounded-none bg-primary/10 dark:bg-primary/20', defaults.range_middle),
                range_end: cn('rounded-r-md bg-primary/15 dark:bg-primary/25', defaults.range_end),
                today: cn('rounded-md bg-zinc-100 dark:bg-zinc-800', defaults.today),
                outside: cn('text-zinc-400 dark:text-zinc-500', defaults.outside),
                disabled: cn('text-zinc-300 opacity-50 dark:text-zinc-600', defaults.disabled),
                hidden: cn('invisible', defaults.hidden),
                ...classNames,
            }}
            components={{
                Dropdown: CalendarDropdown,
                Chevron: ({ orientation, className: chevronClass, ...chevronProps }) => {
                    const Icon =
                        orientation === 'left' ? ChevronLeft : orientation === 'right' ? ChevronRight : ChevronDown;
                    return <Icon className={cn('h-4 w-4 shrink-0', chevronClass)} {...chevronProps} />;
                },
                DayButton: CalendarDayButton,
                ...components,
            }}
            {...props}
        />
    );
}

function CalendarDayButton({ className, day: _day, modifiers, ...props }: React.ComponentProps<typeof DayButton>) {
    const defaults = getDefaultClassNames();
    const ref = React.useRef<HTMLButtonElement>(null);

    React.useEffect(() => {
        if (modifiers.focused) ref.current?.focus();
    }, [modifiers.focused]);

    const endpoint = modifiers.range_start || modifiers.range_end || (modifiers.selected && !modifiers.range_middle);

    return (
        <Button
            ref={ref}
            type="button"
            variant="ghost"
            size="icon"
            data-selected={modifiers.selected || undefined}
            className={cn(
                'h-8 w-8 p-0 font-normal',
                endpoint && 'bg-primary text-primary-foreground hover:bg-primary hover:text-primary-foreground',
                modifiers.range_middle && !endpoint && 'rounded-none bg-transparent text-zinc-900 dark:text-zinc-50',
                !modifiers.selected && modifiers.today && 'bg-zinc-100 dark:bg-zinc-800',
                defaults.day,
                className,
            )}
            {...props}
        />
    );
}
