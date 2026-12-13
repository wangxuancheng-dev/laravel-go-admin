import { Bookmark, Trash2 } from 'lucide-react';
import { useEffect, useState } from 'react';

import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { useT } from '@/lib/i18n';
import type { ListQuery, ListValues } from '@/lib/list-query';
import { cn } from '@/lib/utils';

export type SavedView = { name: string; values: ListValues };

const STORAGE_PREFIX = 'listviews.';

export function readSavedViews(path: string): SavedView[] {
    try {
        const parsed = JSON.parse(localStorage.getItem(STORAGE_PREFIX + path) ?? '[]') as unknown;
        if (!Array.isArray(parsed)) return [];
        return parsed.filter(
            (view): view is SavedView =>
                typeof view?.name === 'string' && typeof view.values === 'object' && view.values !== null,
        );
    } catch {
        return [];
    }
}

function writeSavedViews(path: string, views: SavedView[]) {
    try {
        if (views.length === 0) localStorage.removeItem(STORAGE_PREFIX + path);
        else localStorage.setItem(STORAGE_PREFIX + path, JSON.stringify(views));
    } catch {
        // Private mode / quota — preferences are best-effort.
    }
}

/** The filters and sort that hold a value, which is what a view keeps. */
function filled(values: ListValues): ListValues {
    return Object.fromEntries(Object.entries(values).filter(([, value]) => value !== ''));
}

function sameValues(a: ListValues, b: ListValues) {
    const left = Object.entries(filled(a));
    return left.length === Object.keys(filled(b)).length && left.every(([key, value]) => b[key] === value);
}

/**
 * Named filter sets for one list, kept in this browser. Applying a view
 * replaces every filter, so keys the view doesn't name are cleared.
 */
export function SavedViews({ list }: { list: ListQuery }) {
    const t = useT();
    const [views, setViews] = useState<SavedView[]>([]);
    const [name, setName] = useState('');
    const [open, setOpen] = useState(false);

    useEffect(() => setViews(readSavedViews(list.path)), [list.path]);

    if (views.length === 0 && list.active.length === 0) return null;

    function update(next: SavedView[]) {
        setViews(next);
        writeSavedViews(list.path, next);
    }

    function save() {
        const trimmed = name.trim();
        if (!trimmed) return;
        update([...views.filter((view) => view.name !== trimmed), { name: trimmed, values: filled(list.values) }]);
        setName('');
    }

    function apply(view: SavedView) {
        const patch: ListValues = {};
        for (const key of Object.keys(list.values)) patch[key] = '';
        list.set({ ...patch, ...view.values });
        setOpen(false);
    }

    const current = views.find((view) => sameValues(view.values, list.values));

    return (
        <Popover open={open} onOpenChange={setOpen}>
            <PopoverTrigger asChild>
                <Button type="button" variant="outline" size="sm" className="h-8 max-w-48 shrink-0">
                    <Bookmark className={cn('h-3.5 w-3.5', current && 'fill-current')} />
                    <span className="truncate">{current ? current.name : t('Views')}</span>
                </Button>
            </PopoverTrigger>
            <PopoverContent className="w-64 p-1">
                {views.length > 0 ? (
                    <ul className="max-h-60 overflow-y-auto">
                        {views.map((view) => (
                            <li key={view.name} className="group flex items-center gap-1">
                                <button
                                    type="button"
                                    className={cn(
                                        'min-w-0 flex-1 truncate rounded-sm px-2 py-1.5 text-left text-sm hover:bg-zinc-100 dark:hover:bg-zinc-800',
                                        view === current && 'font-medium',
                                    )}
                                    onClick={() => apply(view)}
                                >
                                    {view.name}
                                </button>
                                <button
                                    type="button"
                                    aria-label={t('Delete view {name}', { name: view.name })}
                                    className="rounded-sm p-1.5 text-zinc-400 hover:bg-zinc-100 hover:text-zinc-700 dark:text-zinc-500 dark:hover:bg-zinc-800 dark:hover:text-zinc-300"
                                    onClick={() => update(views.filter((item) => item !== view))}
                                >
                                    <Trash2 className="h-3.5 w-3.5" />
                                </button>
                            </li>
                        ))}
                    </ul>
                ) : null}
                {list.active.length > 0 && !current ? (
                    <form
                        className={cn(
                            'flex gap-1.5 p-1',
                            views.length > 0 && 'mt-1 border-t border-zinc-100 pt-2 dark:border-zinc-800',
                        )}
                        onSubmit={(event) => {
                            event.preventDefault();
                            save();
                        }}
                    >
                        <Input
                            aria-label={t('View name')}
                            placeholder={t('View name')}
                            value={name}
                            maxLength={40}
                            onChange={(event) => setName(event.target.value)}
                            className="h-8"
                        />
                        <Button type="submit" size="sm" className="h-8 shrink-0" disabled={!name.trim()}>
                            {t('Save view')}
                        </Button>
                    </form>
                ) : null}
            </PopoverContent>
        </Popover>
    );
}
