import { Slot } from '@radix-ui/react-slot';
import { ChevronRight } from 'lucide-react';
import * as React from 'react';

import { cn } from '@/lib/utils';

export function Breadcrumb({ className, ...props }: React.ComponentProps<'nav'>) {
    return <nav aria-label="breadcrumb" className={cn(className)} {...props} />;
}

export function BreadcrumbList({ className, ...props }: React.ComponentProps<'ol'>) {
    return (
        <ol
            className={cn(
                'flex flex-wrap items-center gap-1.5 text-sm break-words text-zinc-500 sm:gap-2.5 dark:text-zinc-400',
                className,
            )}
            {...props}
        />
    );
}

export function BreadcrumbItem({ className, ...props }: React.ComponentProps<'li'>) {
    return <li className={cn('inline-flex items-center gap-1.5', className)} {...props} />;
}

export function BreadcrumbLink({ asChild, className, ...props }: React.ComponentProps<'a'> & { asChild?: boolean }) {
    const Comp = asChild ? Slot : 'a';
    return (
        <Comp className={cn('transition-colors hover:text-zinc-900 dark:hover:text-zinc-50', className)} {...props} />
    );
}

export function BreadcrumbPage({ className, ...props }: React.ComponentProps<'span'>) {
    return (
        <span
            role="link"
            aria-current="page"
            aria-disabled="true"
            className={cn('font-medium text-zinc-900 dark:text-zinc-50', className)}
            {...props}
        />
    );
}

export function BreadcrumbSeparator({ children, className, ...props }: React.ComponentProps<'li'>) {
    return (
        <li role="presentation" aria-hidden="true" className={cn('[&>svg]:h-3.5 [&>svg]:w-3.5', className)} {...props}>
            {children ?? <ChevronRight />}
        </li>
    );
}
