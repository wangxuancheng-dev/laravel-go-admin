import { Check, Copy } from 'lucide-react';
import { useState } from 'react';

import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';
import { toast } from '@/lib/toast';
import { cn } from '@/lib/utils';

/** Prefer pretty JSON when the clipboard value is a JSON document. */
export function clipboardText(value: string): string {
    try {
        return JSON.stringify(JSON.parse(value), null, 2);
    } catch {
        return value;
    }
}

/** Copies a secret or link to the clipboard and confirms with a toast. */
export function CopyButton({
    value,
    label,
    iconOnly = false,
    className,
}: {
    value: string;
    label?: string;
    iconOnly?: boolean;
    className?: string;
}) {
    const t = useT();
    const [copied, setCopied] = useState(false);
    const copyLabel = label ?? t('Copy');

    async function copy() {
        try {
            await navigator.clipboard.writeText(clipboardText(value));
            setCopied(true);
            setTimeout(() => setCopied(false), 2000);
            toast.success(t('Copied to clipboard.'));
        } catch {
            toast.error(t('Could not copy. Select the text and copy it manually.'));
        }
    }

    const Icon = copied ? Check : Copy;
    if (iconOnly) {
        return (
            <Button
                type="button"
                size="icon"
                variant="ghost"
                className={cn('h-6 w-6 shrink-0 text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100', className)}
                aria-label={copyLabel}
                title={copyLabel}
                onClick={copy}
            >
                <Icon aria-hidden className="h-3.5 w-3.5" />
            </Button>
        );
    }

    return (
        <Button type="button" size="sm" variant="outline" className={className} onClick={copy}>
            <Icon aria-hidden className="h-4 w-4" />
            {copyLabel}
        </Button>
    );
}

/** Truncated mono preview with an icon that copies the full value. */
export function CopyableSnippet({
    value,
    preview,
    className,
}: {
    value: string;
    preview?: string;
    className?: string;
}) {
    return (
        <div className={cn('flex max-w-sm items-center gap-0.5', className)}>
            <span
                className="min-w-0 flex-1 truncate font-mono text-[11px] text-zinc-600 dark:text-zinc-400"
                title={value}
            >
                {preview ?? value}
            </span>
            <CopyButton value={value} iconOnly />
        </div>
    );
}

/** A value shown once, such as a new API key, with a copy button. */
export function SecretValue({ value }: { value: string }) {
    return (
        <div className="flex flex-col gap-2 sm:flex-row sm:items-start">
            <p className="min-w-0 flex-1 break-all rounded-md bg-white dark:bg-zinc-950/70 px-3 py-2 font-mono text-sm">
                {value}
            </p>
            <CopyButton value={value} />
        </div>
    );
}
