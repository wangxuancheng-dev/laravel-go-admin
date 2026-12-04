import { Link } from '@inertiajs/react';

import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';

/** Switches a list page between active records and the trash. */
export function TrashToggle({ href, trash }: { href: string; trash: boolean }) {
    const t = useT();
    return (
        <Button asChild size="sm" variant={trash ? 'default' : 'outline'}>
            <Link href={trash ? href : `${href}?trash=1`}>{trash ? t('Back to list') : t('Trash')}</Link>
        </Button>
    );
}
