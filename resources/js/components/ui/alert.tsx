import { cva, type VariantProps } from 'class-variance-authority';
import * as React from 'react';

import { cn } from '@/lib/utils';

const alertVariants = cva('relative w-full rounded-lg border px-4 py-3 text-sm', {
    variants: {
        variant: {
            default: 'border-zinc-200 bg-white text-zinc-700',
            info: 'border-sky-200 bg-sky-50 text-sky-900',
            success: 'border-emerald-200 bg-emerald-50 text-emerald-900',
            warning: 'border-amber-200 bg-amber-50 text-amber-900',
            destructive: 'border-red-200 bg-red-50 text-red-900',
        },
    },
    defaultVariants: {
        variant: 'default',
    },
});

export function Alert({
    className,
    variant,
    ...props
}: React.HTMLAttributes<HTMLDivElement> & VariantProps<typeof alertVariants>) {
    return <div role="alert" className={cn(alertVariants({ variant }), className)} {...props} />;
}

export function AlertTitle({ className, ...props }: React.HTMLAttributes<HTMLHeadingElement>) {
    return <h5 className={cn('mb-1 font-medium leading-none', className)} {...props} />;
}

export function AlertDescription({ className, ...props }: React.HTMLAttributes<HTMLParagraphElement>) {
    return <div className={cn('text-sm opacity-90', className)} {...props} />;
}
