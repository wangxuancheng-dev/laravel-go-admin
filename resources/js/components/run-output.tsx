import { useState } from 'react';

import { useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';

/** Mono block for scheduled-task (or similar) run output; long text collapses. */
export function RunOutput({
    value,
    empty = '-',
    preview = 240,
    className,
}: {
    value?: string | null;
    empty?: string;
    /** Characters shown before “Show more”. */
    preview?: number;
    className?: string;
}) {
    const t = useT();
    const [open, setOpen] = useState(false);
    if (!value) {
        return <span className={className}>{empty}</span>;
    }

    const long = value.length > preview;
    const text = !long || open ? value : `${value.slice(0, preview)}…`;

    return (
        <div className={cn('space-y-1', className)}>
            <pre className="max-w-lg whitespace-pre-wrap font-mono text-xs break-words text-zinc-600 dark:text-zinc-300">
                {text}
            </pre>
            {long ? (
                <button
                    type="button"
                    className="text-xs text-zinc-500 underline-offset-4 hover:underline dark:text-zinc-400"
                    onClick={() => setOpen((v) => !v)}
                >
                    {open ? t('Show less') : t('Show more')}
                </button>
            ) : null}
        </div>
    );
}
