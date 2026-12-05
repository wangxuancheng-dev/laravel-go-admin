import * as React from 'react';

import { cn } from '@/lib/utils';

export function Table({
    className,
    containerClassName,
    ...props
}: React.HTMLAttributes<HTMLTableElement> & { containerClassName?: string }) {
    return (
        <div className={cn('relative w-full overflow-auto', containerClassName)}>
            <table className={cn('w-full caption-bottom text-sm', className)} {...props} />
        </div>
    );
}

export function TableHeader({ className, ...props }: React.HTMLAttributes<HTMLTableSectionElement>) {
    return <thead className={cn('[&_tr]:border-b', className)} {...props} />;
}

export function TableBody({ className, ...props }: React.HTMLAttributes<HTMLTableSectionElement>) {
    return <tbody className={cn('[&_tr:last-child]:border-0', className)} {...props} />;
}

export function TableRow({ className, ...props }: React.HTMLAttributes<HTMLTableRowElement>) {
    return (
        <tr
            className={cn(
                'border-b border-zinc-100 transition-colors hover:bg-zinc-50/80 data-[state=selected]:bg-zinc-50 dark:border-zinc-800 dark:hover:bg-zinc-900/80 dark:data-[state=selected]:bg-zinc-900',
                className,
            )}
            {...props}
        />
    );
}

export function TableHead({ className, ...props }: React.ThHTMLAttributes<HTMLTableCellElement>) {
    return (
        <th
            className={cn('h-10 px-3 text-left align-middle font-medium text-zinc-500 dark:text-zinc-400', className)}
            {...props}
        />
    );
}

export function TableCell({ className, ...props }: React.TdHTMLAttributes<HTMLTableCellElement>) {
    return <td className={cn('p-3 align-middle', className)} {...props} />;
}
