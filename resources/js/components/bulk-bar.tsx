import type { PropsWithChildren } from 'react';

import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';

/**
 * Actions for the rows selected in a list; hidden while nothing is selected.
 * Use `inline` inside `DataTable` `toolbarStart` so bulk actions share a row
 * with column settings / refresh.
 */
export function BulkBar({
    count,
    onClear,
    inline = false,
    children,
}: PropsWithChildren<{ count: number; onClear: () => void; inline?: boolean }>) {
    const t = useT();
    if (count === 0) return null;

    return (
        <div
            className={cn(
                'flex min-w-0 flex-wrap items-center gap-2',
                !inline &&
                    'sticky top-14 z-30 rounded-xl border border-zinc-200 bg-zinc-50 px-3 py-2 shadow-sm md:top-2 dark:border-zinc-800 dark:bg-zinc-900',
            )}
        >
            <span className="text-sm text-zinc-600 dark:text-zinc-400">{t('{count} selected', { count })}</span>
            <div className="flex flex-wrap items-center gap-2">{children}</div>
            <Button size="sm" variant="ghost" className={cn(!inline && 'ml-auto')} onClick={onClear}>
                {t('Clear selection')}
            </Button>
        </div>
    );
}
