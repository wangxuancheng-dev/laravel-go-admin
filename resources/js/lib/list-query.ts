import { router } from '@inertiajs/react';
import type { OnChangeFn, SortingState } from '@tanstack/react-table';
import { useEffect, useMemo, useRef, useState } from 'react';

import type { Translate } from '@/lib/i18n';

export type ListValues = Record<string, string>;
export type SortDir = 'asc' | 'desc';

/** How long typing pauses before a text filter applies. */
export const FILTER_DEBOUNCE_MS = 400;

type Options = {
    /** The server's default order; it is left out of the URL. */
    defaultSort?: { column: string; dir: SortDir };
    /** Columns the server accepts in `sort`. */
    sortable?: string[];
    /** Params sent with every visit but never shown or cleared, such as `trash`. */
    fixed?: Record<string, string | undefined>;
    /** Runs before each visit, such as to drop a row selection that no longer applies. */
    onVisit?: () => void;
};

/**
 * A list page's filters and sort, kept in its URL. Selects apply at once and
 * text filters after a short pause, so there is no Filter button to press.
 */
export function useListQuery(path: string, initial: ListValues, options: Options = {}) {
    const { defaultSort = { column: 'id', dir: 'desc' }, sortable = [], fixed = {}, onVisit } = options;
    const [values, setValues] = useState(initial);
    const [pending, setPending] = useState(false);
    const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
    useEffect(() => () => clearTimeout(timer.current), []);

    function paramsFor(next: ListValues) {
        const out: Record<string, string> = {};
        for (const [key, value] of Object.entries({ ...next, ...fixed })) {
            if (value) out[key] = value.trim();
        }
        if (
            (out.sort ?? defaultSort.column) === defaultSort.column &&
            (out.dir ?? defaultSort.dir) === defaultSort.dir
        ) {
            delete out.sort;
            delete out.dir;
        }
        return out;
    }

    function visit(next: ListValues) {
        clearTimeout(timer.current);
        onVisit?.();
        setPending(true);
        router.get(path, paramsFor(next), {
            preserveState: true,
            preserveScroll: true,
            replace: true,
            onFinish: () => setPending(false),
        });
    }

    /** Changes filters; `debounce` waits for typing to pause first. */
    function set(patch: ListValues, debounce = false) {
        const next = { ...values, ...patch };
        setValues(next);
        clearTimeout(timer.current);
        if (debounce) timer.current = setTimeout(() => visit(next), FILTER_DEBOUNCE_MS);
        else visit(next);
    }

    /** Applies a pending text filter now, such as when Enter is pressed. */
    function flush() {
        visit(values);
    }

    /** Reloads the current page of results, keeping filters, sort and page. */
    function refresh() {
        clearTimeout(timer.current);
        setPending(true);
        router.reload({ onFinish: () => setPending(false) });
    }

    function clear() {
        const next: ListValues = {};
        for (const key of Object.keys(values)) {
            next[key] = key === 'sort' || key === 'dir' ? values[key] : '';
        }
        set(next);
    }

    const sortColumn = sortable.includes(values.sort ?? '') ? values.sort : defaultSort.column;
    const sortDir: SortDir =
        values.sort && sortable.includes(values.sort) ? (values.dir === 'asc' ? 'asc' : 'desc') : defaultSort.dir;
    const sorting = useMemo<SortingState>(() => [{ id: sortColumn, desc: sortDir === 'desc' }], [sortColumn, sortDir]);

    const onSortingChange: OnChangeFn<SortingState> = (updater) => {
        const first = (typeof updater === 'function' ? updater(sorting) : updater)[0];
        if (!first || !sortable.includes(first.id)) return;
        set({ sort: first.id, dir: first.desc ? 'desc' : 'asc' });
    };

    const active = Object.entries(values).filter(([key, value]) => key !== 'sort' && key !== 'dir' && value !== '');

    return {
        /** The list's URL path, which also keys its saved views. */
        path,
        values,
        set,
        flush,
        refresh,
        clear,
        sorting,
        onSortingChange,
        /** True while a filter/sort visit is in flight. */
        pending,
        /** Filters that hold a value, for chips and empty-state wording. */
        active,
        /** The current query as URL params, for export links and the trash toggle. */
        params: paramsFor(values),
        /** Props that hand the list's sort to DataTable. */
        tableSort: { sorting, onSortingChange, sortableColumns: sortable },
    };
}

export type ListQuery = ReturnType<typeof useListQuery>;

/** Empty-state copy for a filtered, trash, or bare list. */
export function listEmptyMessage(
    t: Translate,
    list: Pick<ListQuery, 'active'>,
    options: { trash?: boolean; empty: string },
): string {
    if (list.active.length > 0) return t('No results match your filters.');
    if (options.trash) return t('Trash is empty.');
    return options.empty;
}
