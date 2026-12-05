import { Check, Copy } from 'lucide-react';
import { useState } from 'react';

import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';
import { toast } from '@/lib/toast';

/** Copies a secret or link to the clipboard and confirms with a toast. */
export function CopyButton({ value, label }: { value: string; label?: string }) {
    const t = useT();
    const [copied, setCopied] = useState(false);

    async function copy() {
        try {
            await navigator.clipboard.writeText(value);
            setCopied(true);
            setTimeout(() => setCopied(false), 2000);
            toast.success(t('Copied to clipboard.'));
        } catch {
            toast.error(t('Could not copy. Select the text and copy it manually.'));
        }
    }

    const Icon = copied ? Check : Copy;
    return (
        <Button type="button" size="sm" variant="outline" onClick={copy}>
            <Icon aria-hidden className="h-4 w-4" />
            {label ?? t('Copy')}
        </Button>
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
