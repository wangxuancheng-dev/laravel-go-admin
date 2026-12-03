import { usePage } from '@inertiajs/react';

import { useT } from '@/lib/i18n';
import type { SharedProps } from '@/types';

export function FlashStatus() {
    const { status } = usePage<SharedProps>().props;
    const t = useT();
    return status ? (
        <p role="status" className="rounded-xl border border-zinc-200 bg-white px-4 py-3 text-sm text-zinc-700">
            {t(status)}
        </p>
    ) : null;
}
