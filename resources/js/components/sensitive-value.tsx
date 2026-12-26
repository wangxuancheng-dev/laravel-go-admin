import { Eye } from 'lucide-react';
import { useState } from 'react';

import { useT } from '@/lib/i18n';
import { requestJSON } from '@/lib/http';
import { toast } from '@/lib/toast';
import { useCan } from '@/lib/utils';

/** A value the server may have masked, with a button that fetches it whole (the privacy module logs each look). */
export function SensitiveValue({ type, id, field, value }: { type: string; id: number; field: string; value: string }) {
    const t = useT();
    const canReveal = useCan()('privacy.reveal');
    const [whole, setWhole] = useState<string | null>(null);
    const [busy, setBusy] = useState(false);

    async function reveal() {
        setBusy(true);
        try {
            const found = await requestJSON<{ value: string }>('/admin/privacy/reveals', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ type, id, field }),
            });
            setWhole(found?.value ?? null);
        } catch (error) {
            toast.error(error instanceof Error ? error.message : t('Something went wrong on our side.'));
        } finally {
            setBusy(false);
        }
    }

    if (whole !== null) return <span className="break-all">{whole}</span>;
    if (!canReveal || !value.includes('****')) return value;
    return (
        <span className="inline-flex items-center gap-1">
            {value}
            <button
                type="button"
                title={t('Show in full')}
                aria-label={t('Show in full')}
                disabled={busy}
                onClick={() => void reveal()}
                className="rounded p-0.5 text-muted-foreground hover:text-foreground disabled:opacity-50"
            >
                <Eye className="size-3.5" />
            </button>
        </span>
    );
}
