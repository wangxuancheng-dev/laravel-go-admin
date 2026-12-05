import type { LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';

import { cn } from '@/lib/utils';

export function EmptyState({
    icon: Icon,
    title,
    description,
    action,
    className,
}: {
    icon?: LucideIcon;
    title: string;
    description?: string;
    action?: ReactNode;
    className?: string;
}) {
    return (
        <div
            className={cn(
                'flex flex-col items-center justify-center rounded-lg border border-dashed border-zinc-200 px-6 py-12 text-center dark:border-zinc-800',
                className,
            )}
        >
            {Icon ? <Icon className="mb-3 h-8 w-8 text-zinc-300 dark:text-zinc-600" aria-hidden /> : null}
            <p className="text-sm font-medium text-zinc-800 dark:text-zinc-200">{title}</p>
            {description ? (
                <p className="mt-1 max-w-sm text-sm text-zinc-500 dark:text-zinc-400">{description}</p>
            ) : null}
            {action ? <div className="mt-4">{action}</div> : null}
        </div>
    );
}
