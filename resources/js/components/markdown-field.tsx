import type { ComponentProps } from 'react';

import { FieldError } from '@/components/form-fields';
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import { useT } from '@/lib/i18n';

/**
 * Lightweight rich-text stand-in: Markdown in a textarea.
 * Enough for notes/descriptions without pulling in a full editor.
 */
export function MarkdownField({
    id,
    label,
    error,
    hint,
    ...props
}: ComponentProps<typeof Textarea> & { id: string; label: string; error?: string; hint?: string }) {
    const t = useT();
    return (
        <div className="space-y-2">
            <Label htmlFor={id}>{label}</Label>
            <Textarea id={id} aria-invalid={Boolean(error)} className="min-h-32 font-mono text-sm" {...props} />
            <p className="text-xs text-zinc-500">{hint ?? t('Markdown supported.')}</p>
            <FieldError message={error} />
        </div>
    );
}
