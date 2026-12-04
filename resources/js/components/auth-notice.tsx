import { usePage } from '@inertiajs/react';

import { useT } from '@/lib/i18n';

/** Flash messages and local failures on sign-in pages, which have no toast. */
export function AuthNotice({ error }: { error?: string | null }) {
    const t = useT();
    const { flash } = usePage();
    const failure = error || flash.error;

    return (
        <>
            {flash.status ? (
                <p role="status" className="mb-4 rounded-md bg-emerald-50 px-3 py-2 text-sm text-emerald-800">
                    {t(flash.status)}
                </p>
            ) : null}
            {failure ? (
                <p role="alert" className="mb-4 rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">
                    {t(failure)}
                </p>
            ) : null}
        </>
    );
}
