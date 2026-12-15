import { RefreshCw, Search, SlidersHorizontal, X } from 'lucide-react';
import {
    Children,
    createContext,
    useContext,
    useEffect,
    useState,
    type PropsWithChildren,
    type ReactNode,
} from 'react';

import { SavedViews } from '@/components/saved-views';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useT } from '@/lib/i18n';
import type { ListQuery } from '@/lib/list-query';
import { cn } from '@/lib/utils';

type Field = { label: string; display?: (value: string) => string };

/** Short bars sit beside search; longer bars stack with visible labels. */
const FilterLayoutContext = createContext<'inline' | 'stack'>('stack');

/**
 * A list page's filter bar: a search box that applies as you type, the page's
 * own filter controls, and a chip per active filter that removes it.
 *
 * A short filter set (≤2 controls) stays on the search row — no second band of
 * height. Longer sets collapse until opened (or until one filter is active).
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
    const extraCount = Children.count(children);
    const hasExtras = extraCount > 0;
    const collapsible = extraCount > 2;
    const inline = hasExtras && !collapsible;
    // Few filters, no search, or an active filter → show the row immediately.
    const [filtersOpen, setFiltersOpen] = useState(extraActive > 0 || !search || !collapsible);

    useEffect(() => {
        if (extraActive > 0) setFiltersOpen(true);
    }, [extraActive]);

    const extras = hasExtras ? (
        <FilterLayoutContext.Provider value={inline ? 'inline' : 'stack'}>{children}</FilterLayoutContext.Provider>
    ) : null;

    return (
        <div className="space-y-2">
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
                {inline ? extras : null}
                {collapsible ? (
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
                            <span className="rounded-full bg-primary px-1.5 py-0.5 text-[10px] leading-none text-primary-foreground">
                                {extraActive}
                            </span>
                        ) : null}
                    </Button>
                ) : null}
                <SavedViews list={list} />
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
            {collapsible && filtersOpen ? (
                <div className="flex flex-wrap items-end gap-x-3 gap-y-2">{extras}</div>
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
    const layout = useContext(FilterLayoutContext);

    return (
        <div className={cn(layout === 'inline' ? 'w-auto shrink-0' : 'flex w-full flex-col gap-1.5 sm:w-auto')}>
            <Label
                htmlFor={id}
                className={
                    layout === 'inline' ? 'sr-only' : 'text-[11px] leading-none text-zinc-500 dark:text-zinc-400'
                }
            >
                {label}
            </Label>
            {children}
        </div>
    );
}
