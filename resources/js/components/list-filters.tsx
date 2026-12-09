import { RefreshCw, Search, SlidersHorizontal, X } from 'lucide-react';
import { Children, useEffect, useState, type PropsWithChildren, type ReactNode } from 'react';

import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useT } from '@/lib/i18n';
import type { ListQuery } from '@/lib/list-query';
import { cn } from '@/lib/utils';

type Field = { label: string; display?: (value: string) => string };

/**
 * A list page's filter bar: a search box that applies as you type, the page's
 * own filter controls, and a chip per active filter that removes it.
 *
 * Extra filters stay collapsed until opened (or until one is active), so the
 * table sits closer to the search row on short screens.
 */
export function ListFilters({
    list,
    search,
    searchPlaceholder,
    fields = {},
    showRefresh = false,
    children,
}: PropsWithChildren<{
    list: ListQuery;
    /** The query key of the search box, usually `q`; leave out for lists without one. */
    search?: string;
    searchPlaceholder?: string;
    /** How each filter key reads as a chip. */
    fields?: Record<string, Field>;
    /**
     * Filter-bar refresh. Off by default — list tables use `DataTable` `onRefresh`
     * above the grid. Turn on for card/list pages without a table toolbar.
     */
    showRefresh?: boolean;
}>) {
    const t = useT();
    const chips = list.active.filter(([key]) => key in fields || key === search);
    const extraActive = chips.filter(([key]) => key !== search).length;
    const hasExtras = Children.count(children) > 0;
    // No search box → open filters by default so the bar isn't just an empty toggle.
    const [filtersOpen, setFiltersOpen] = useState(extraActive > 0 || !search);

    useEffect(() => {
        if (extraActive > 0) setFiltersOpen(true);
    }, [extraActive]);

    return (
        <div className="space-y-1.5">
            <div className="flex flex-wrap items-center gap-2">
                {search ? (
                    <div className="relative min-w-0 flex-1 sm:max-w-xs sm:flex-none">
                        <Search
                            aria-hidden
                            className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-zinc-400 dark:text-zinc-500"
                        />
                        <Input
                            type="search"
                            aria-label={t('Search')}
                            value={list.values[search] ?? ''}
                            onChange={(event) => list.set({ [search]: event.target.value }, true)}
                            onKeyDown={(event) => {
                                if (event.key === 'Enter') {
                                    event.preventDefault();
                                    list.flush();
                                }
                            }}
                            placeholder={searchPlaceholder ?? t('Search')}
                            className="h-8 pl-8"
                        />
                    </div>
                ) : null}
                {hasExtras ? (
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        className="h-8 shrink-0"
                        aria-expanded={filtersOpen}
                        onClick={() => setFiltersOpen((open) => !open)}
                    >
                        <SlidersHorizontal className="h-3.5 w-3.5" />
                        {t('Filters')}
                        {extraActive > 0 ? (
                            <span className="rounded-full bg-zinc-900 px-1.5 py-0.5 text-[10px] leading-none text-white dark:bg-zinc-50 dark:text-zinc-900">
                                {extraActive}
                            </span>
                        ) : null}
                    </Button>
                ) : null}
                {showRefresh ? (
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        className={cn('ml-auto h-8 w-8 shrink-0 p-0', !search && hasExtras && 'md:order-last')}
                        aria-label={t('Refresh')}
                        title={t('Refresh')}
                        disabled={list.pending}
                        onClick={list.refresh}
                    >
                        <RefreshCw className={cn('h-3.5 w-3.5', list.pending && 'animate-spin')} />
                    </Button>
                ) : null}
            </div>
            {hasExtras && filtersOpen ? (
                <div className="flex flex-wrap items-end gap-x-3 gap-y-1.5">{children}</div>
            ) : null}
            {chips.length > 0 ? (
                <div className="flex flex-wrap items-center gap-1.5">
                    {chips.map(([key, value]) => {
                        const field = key === search ? { label: t('Search') } : fields[key];
                        return (
                            <span
                                key={key}
                                className="inline-flex items-center gap-1 rounded-full bg-zinc-100 py-0.5 pr-1 pl-2 text-[11px] text-zinc-700 dark:bg-zinc-800 dark:text-zinc-300"
                            >
                                {field.label}: {field.display ? field.display(value) : value}
                                <button
                                    type="button"
                                    aria-label={t('Remove filter {name}', { name: field.label })}
                                    className="rounded-full p-0.5 text-zinc-400 hover:bg-zinc-200 hover:text-zinc-700 dark:text-zinc-500 dark:hover:bg-zinc-700 dark:hover:text-zinc-300"
                                    onClick={() => list.set({ [key]: '' })}
                                >
                                    <X className="h-3 w-3" />
                                </button>
                            </span>
                        );
                    })}
                    <Button
                        type="button"
                        size="sm"
                        variant="ghost"
                        className="h-6 px-2 text-[11px]"
                        onClick={list.clear}
                    >
                        {t('Clear all')}
                    </Button>
                </div>
            ) : null}
        </div>
    );
}

/** A labelled control inside ListFilters. */
export function FilterField({ id, label, children }: { id: string; label: string; children: ReactNode }) {
    return (
        <div className="w-full space-y-0.5 sm:w-auto">
            <Label htmlFor={id} className="text-[11px] leading-none text-zinc-500 dark:text-zinc-400">
                {label}
            </Label>
            {children}
        </div>
    );
}

export const filterSelectClass =
    'flex h-8 w-full min-w-0 rounded-md border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900 px-2.5 text-sm sm:w-auto sm:min-w-32';
