import { Check, ChevronsUpDown, X } from 'lucide-react';
import { useEffect, useId, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from 'react';

import { useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';

export type ComboboxOption = { value: string; label: string; hint?: string };

type BaseProps = {
    id?: string;
    options: ComboboxOption[];
    placeholder?: string;
    disabled?: boolean;
    invalid?: boolean;
    className?: string;
};

const triggerClass =
    'flex min-h-9 w-full items-center gap-2 rounded-md border border-zinc-200 bg-white px-3 py-1 text-left text-sm shadow-sm transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-400 disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-red-400 dark:border-zinc-800 dark:bg-zinc-950 dark:focus-visible:ring-zinc-600';

/** A dropdown with a search box that picks one value. */
export function Combobox({
    value,
    onChange,
    clearable = false,
    ...base
}: BaseProps & {
    value: string;
    onChange: (value: string) => void;
    clearable?: boolean;
}) {
    const selected = base.options.find((option) => option.value === value);

    return (
        <Picker
            {...base}
            isSelected={(option) => option.value === value}
            onPick={(picked, close) => {
                onChange(picked);
                close();
            }}
            onClear={clearable && value !== '' ? () => onChange('') : undefined}
        >
            {selected ? (
                <span className="truncate">{selected.label}</span>
            ) : value ? (
                <span className="truncate">{value}</span>
            ) : null}
        </Picker>
    );
}

/** A dropdown with a search box that toggles several values, shown as chips. */
export function MultiCombobox({
    value,
    onChange,
    creatable = false,
    ...base
}: BaseProps & {
    value: string[];
    onChange: (value: string[]) => void;
    creatable?: boolean;
}) {
    const labels = new Map(base.options.map((option) => [option.value, option.label]));
    const toggle = (item: string) =>
        onChange(value.includes(item) ? value.filter((v) => v !== item) : [...value, item]);

    return (
        <Picker
            {...base}
            creatable={creatable}
            isSelected={(option) => value.includes(option.value)}
            onPick={toggle}
            onClear={value.length > 0 ? () => onChange([]) : undefined}
        >
            {value.length > 0 ? (
                <span className="flex flex-wrap gap-1">
                    {value.map((item) => (
                        <span
                            key={item}
                            className="inline-flex items-center gap-1 rounded bg-zinc-100 dark:bg-zinc-800 px-1.5 py-0.5 text-xs text-zinc-700 dark:text-zinc-300"
                        >
                            {labels.get(item) ?? item}
                            {!base.disabled && (
                                <X
                                    aria-hidden
                                    className="h-3 w-3 cursor-pointer text-zinc-400 dark:text-zinc-500 hover:text-zinc-700 dark:hover:text-zinc-300"
                                    onClick={(event) => {
                                        event.stopPropagation();
                                        toggle(item);
                                    }}
                                />
                            )}
                        </span>
                    ))}
                </span>
            ) : null}
        </Picker>
    );
}

function Picker({
    id,
    options,
    placeholder,
    disabled,
    invalid,
    className,
    creatable = false,
    isSelected,
    onPick,
    onClear,
    children,
}: BaseProps & {
    creatable?: boolean;
    isSelected: (option: ComboboxOption) => boolean;
    onPick: (value: string, close: () => void) => void;
    onClear?: () => void;
    children: ReactNode;
}) {
    const t = useT();
    const listId = useId();
    const root = useRef<HTMLDivElement>(null);
    const trigger = useRef<HTMLButtonElement>(null);
    const [open, setOpen] = useState(false);
    const [query, setQuery] = useState('');
    const [active, setActive] = useState(0);

    const matches = useMemo(() => {
        const term = query.trim().toLowerCase();
        const found = term
            ? options.filter(
                  (option) => option.label.toLowerCase().includes(term) || option.value.toLowerCase().includes(term),
              )
            : options;
        const exact = options.some((option) => option.value === query.trim());
        return creatable && term && !exact
            ? [
                  ...found,
                  {
                      value: query.trim(),
                      label: t('Add "{value}"', { value: query.trim() }),
                  },
              ]
            : found;
    }, [creatable, options, query, t]);

    useEffect(() => {
        if (!open) return;
        const onDown = (event: MouseEvent) => {
            if (!root.current?.contains(event.target as Node)) setOpen(false);
        };
        document.addEventListener('mousedown', onDown);
        return () => document.removeEventListener('mousedown', onDown);
    }, [open]);

    function show() {
        setQuery('');
        setActive(0);
        setOpen(true);
    }

    function close() {
        setOpen(false);
        trigger.current?.focus();
    }

    function pick(option: ComboboxOption | undefined) {
        if (!option) return;
        onPick(option.value, close);
        setQuery('');
    }

    function onKeyDown(event: KeyboardEvent) {
        if (event.key === 'ArrowDown') {
            event.preventDefault();
            setActive((i) => Math.min(i + 1, matches.length - 1));
        } else if (event.key === 'ArrowUp') {
            event.preventDefault();
            setActive((i) => Math.max(i - 1, 0));
        } else if (event.key === 'Enter') {
            event.preventDefault();
            pick(matches[active]);
        } else if (event.key === 'Escape') {
            event.preventDefault();
            close();
        }
    }

    return (
        <div ref={root} className={cn('relative w-full', className)}>
            <button
                ref={trigger}
                id={id}
                type="button"
                role="combobox"
                aria-expanded={open}
                aria-controls={listId}
                aria-invalid={invalid || undefined}
                disabled={disabled}
                className={cn(triggerClass, className)}
                onClick={() => (open ? setOpen(false) : show())}
                onKeyDown={(event) => {
                    if (!open && (event.key === 'ArrowDown' || event.key === 'Enter')) {
                        event.preventDefault();
                        show();
                    }
                }}
            >
                <span className="min-w-0 flex-1 overflow-hidden">
                    {children ?? (
                        <span className="block truncate text-zinc-400 dark:text-zinc-500">
                            {placeholder ?? t('Select...')}
                        </span>
                    )}
                </span>
                {onClear && !disabled ? (
                    <X
                        aria-label={t('Clear')}
                        className="h-4 w-4 shrink-0 text-zinc-400 dark:text-zinc-500 hover:text-zinc-700 dark:hover:text-zinc-300"
                        onClick={(event) => {
                            event.stopPropagation();
                            onClear();
                        }}
                    />
                ) : null}
                <ChevronsUpDown aria-hidden className="h-4 w-4 shrink-0 text-zinc-400 dark:text-zinc-500" />
            </button>
            {open && (
                <div className="absolute z-40 mt-1 w-full min-w-48 rounded-md border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900 shadow-lg">
                    <input
                        autoFocus
                        aria-label={t('Search')}
                        className="w-full border-b border-zinc-100 dark:border-zinc-800 bg-transparent px-3 py-2 text-sm outline-none placeholder:text-zinc-400 dark:placeholder:text-zinc-500 dark:text-zinc-500"
                        placeholder={t('Search...')}
                        value={query}
                        onChange={(event) => {
                            setQuery(event.target.value);
                            setActive(0);
                        }}
                        onKeyDown={onKeyDown}
                    />
                    <ul id={listId} role="listbox" className="max-h-60 overflow-y-auto py-1">
                        {matches.length === 0 ? (
                            <li className="px-3 py-2 text-sm text-zinc-500 dark:text-zinc-400">{t('No matches.')}</li>
                        ) : (
                            matches.map((option, index) => {
                                const chosen = isSelected(option);
                                return (
                                    <li
                                        key={option.value + ':' + index}
                                        role="option"
                                        aria-selected={chosen}
                                        className={cn(
                                            'flex cursor-pointer items-center gap-2 px-3 py-1.5 text-sm',
                                            index === active && 'bg-zinc-100 dark:bg-zinc-800',
                                        )}
                                        onMouseEnter={() => setActive(index)}
                                        onMouseDown={(event) => event.preventDefault()}
                                        onClick={() => pick(option)}
                                    >
                                        <Check
                                            aria-hidden
                                            className={cn('h-4 w-4 shrink-0', chosen ? 'opacity-100' : 'opacity-0')}
                                        />
                                        <span className="min-w-0 flex-1 truncate">{option.label}</span>
                                        {option.hint ? (
                                            <span className="shrink-0 text-xs text-zinc-400 dark:text-zinc-500">
                                                {option.hint}
                                            </span>
                                        ) : null}
                                    </li>
                                );
                            })
                        )}
                    </ul>
                </div>
            )}
        </div>
    );
}

/** Splits a comma-separated list such as "a, b" into ["a", "b"]. */
export function splitList(value: string): string[] {
    return value
        .split(',')
        .map((part) => part.trim())
        .filter(Boolean);
}
