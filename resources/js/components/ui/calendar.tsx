import { ChevronDown, ChevronLeft, ChevronRight } from 'lucide-react';
import * as React from 'react';
import { DayPicker, getDefaultClassNames, type DayButton } from 'react-day-picker';

import { Button, buttonVariants } from '@/components/ui/button';
import { cn } from '@/lib/utils';

export type CalendarProps = React.ComponentProps<typeof DayPicker>;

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
                months: cn('relative flex flex-col gap-4', defaults.months),
                month: cn('flex w-full flex-col gap-4', defaults.month),
                nav: cn('absolute inset-x-0 top-0 flex w-full items-center justify-between', defaults.nav),
                button_previous: cn(
                    buttonVariants({ variant: 'ghost' }),
                    'h-8 w-8 p-0 aria-disabled:opacity-50',
                    defaults.button_previous,
                ),
                button_next: cn(
                    buttonVariants({ variant: 'ghost' }),
                    'h-8 w-8 p-0 aria-disabled:opacity-50',
                    defaults.button_next,
                ),
                month_caption: cn('flex h-8 w-full items-center justify-center px-8', defaults.month_caption),
                dropdowns: cn('flex h-8 items-center justify-center gap-1.5 text-sm font-medium', defaults.dropdowns),
                // Custom classes after defaults so Windows native <select> can't force a wrap.
                dropdown_root: cn(
                    defaults.dropdown_root,
                    'relative flex h-8 items-center overflow-hidden rounded-md border border-zinc-200 dark:border-zinc-800',
                ),
                dropdown: cn(defaults.dropdown, 'absolute inset-0 z-10 h-full w-full cursor-pointer opacity-0'),
                caption_label: cn(
                    defaults.caption_label,
                    'flex h-8 items-center gap-1 px-2 text-sm font-medium whitespace-nowrap',
                ),
                month_grid: cn('w-full border-collapse', defaults.month_grid),
                weekdays: cn('flex', defaults.weekdays),
                weekday: cn(
                    'w-8 flex-1 text-center text-[0.8rem] font-normal text-zinc-500 dark:text-zinc-400',
                    defaults.weekday,
                ),
                week: cn('mt-2 flex w-full', defaults.week),
                day: cn('relative h-8 w-8 p-0 text-center text-sm', defaults.day),
                today: cn('rounded-md bg-zinc-100 dark:bg-zinc-800', defaults.today),
                outside: cn('text-zinc-400 dark:text-zinc-500', defaults.outside),
                disabled: cn('text-zinc-300 opacity-50 dark:text-zinc-600', defaults.disabled),
                hidden: cn('invisible', defaults.hidden),
                ...classNames,
            }}
            components={{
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

    return (
        <Button
            ref={ref}
            type="button"
            variant="ghost"
            size="icon"
            data-selected={modifiers.selected || undefined}
            className={cn(
                'h-8 w-8 p-0 font-normal',
                modifiers.selected &&
                    'bg-zinc-900 text-zinc-50 hover:bg-zinc-900 hover:text-zinc-50 dark:bg-zinc-50 dark:text-zinc-900 dark:hover:bg-zinc-200 dark:hover:text-zinc-900',
                !modifiers.selected && modifiers.today && 'bg-zinc-100 dark:bg-zinc-800',
                defaults.day,
                className,
            )}
            {...props}
        />
    );
}
