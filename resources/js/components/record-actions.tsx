import { Link, router } from '@inertiajs/react';

import { useConfirm } from '@/components/confirm-dialog';
import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';

export function RecordActions({
    href,
    name,
    canEdit = true,
    canDelete = true,
}: {
    href: string;
    name: string;
    canEdit?: boolean;
    canDelete?: boolean;
}) {
    const t = useT();
    const confirm = useConfirm();

    async function destroy() {
        const confirmed = await confirm({
            title: t('Delete "{name}"?', { name }),
            description: t("This can't be undone."),
            confirmLabel: t('Delete'),
            destructive: true,
        });
        if (confirmed) router.delete(href, { preserveScroll: true });
    }

    return (
        <div className="flex gap-2">
            {canEdit && (
                <Button asChild size="sm" variant="outline">
                    <Link href={`${href}/edit`}>{t('Edit')}</Link>
                </Button>
            )}
            {canDelete && (
                <Button size="sm" variant="destructive" onClick={destroy}>
                    {t('Delete')}
                </Button>
            )}
        </div>
    );
}
