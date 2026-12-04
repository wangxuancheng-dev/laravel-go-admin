import { Link } from '@inertiajs/react';

import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';

/** Switches a list page between active records and the trash, keeping other query params. */
export function TrashToggle({
    href,
    trash,
    params,
}: {
    href: string;
    trash: boolean;
    params?: Record<string, string | number | boolean | undefined | null>;
}) {
    const t = useT();

    function link(toTrash: boolean) {
        const query = new URLSearchParams();
        Object.entries(params ?? {}).forEach(([key, value]) => {
            if (key === 'trash' || value === undefined || value === null || value === '' || value === false) return;
            query.set(key, String(value));
        });
        if (toTrash) query.set('trash', '1');
        const qs = query.toString();
        return qs ? `${href}?${qs}` : href;
    }

    return (
        <Button asChild size="sm" variant={trash ? 'default' : 'outline'}>
            <Link href={trash ? link(false) : link(true)}>{trash ? t('Back to list') : t('Trash')}</Link>
        </Button>
    );
}
