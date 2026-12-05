import { Check } from 'lucide-react';

import { cn } from '@/lib/utils';

export type StepItem = {
    id: string;
    title: string;
    description?: string;
};

export function Steps({
    steps,
    current,
    className,
}: {
    steps: StepItem[];
    /** 0-based index of the active step. */
    current: number;
    className?: string;
}) {
    return (
        <ol className={cn('flex flex-col gap-4 sm:flex-row sm:items-start', className)}>
            {steps.map((step, index) => {
                const done = index < current;
                const active = index === current;
                return (
                    <li key={step.id} className="flex flex-1 items-start gap-3">
                        <span
                            className={cn(
                                'flex h-8 w-8 shrink-0 items-center justify-center rounded-full border text-sm font-medium',
                                done &&
                                    'border-zinc-900 bg-zinc-900 text-white dark:border-zinc-50 dark:bg-zinc-50 dark:text-zinc-900',
                                active && 'border-zinc-900 text-zinc-900 dark:border-zinc-50 dark:text-zinc-50',
                                !done &&
                                    !active &&
                                    'border-zinc-200 text-zinc-400 dark:border-zinc-800 dark:text-zinc-500',
                            )}
                        >
                            {done ? <Check className="h-4 w-4" /> : index + 1}
                        </span>
                        <div className="min-w-0 pt-1">
                            <p
                                className={cn(
                                    'text-sm font-medium',
                                    active || done
                                        ? 'text-zinc-900 dark:text-zinc-50'
                                        : 'text-zinc-400 dark:text-zinc-500',
                                )}
                            >
                                {step.title}
                            </p>
                            {step.description ? (
                                <p className="mt-0.5 text-xs text-zinc-500 dark:text-zinc-400">{step.description}</p>
                            ) : null}
                        </div>
                    </li>
                );
            })}
        </ol>
    );
}
