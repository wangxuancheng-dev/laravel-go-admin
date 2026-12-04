import { Link, router } from '@inertiajs/react';

import { useConfirm } from '@/components/confirm-dialog';
import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';

export function RecordActions({
    href,
    name,
    canEdit = true,
    canDelete = true,
    trash = false,
}: {
    href: string;
    name: string;
    canEdit?: boolean;
    canDelete?: boolean;
    trash?: boolean;
}) {
    const t = useT();
    const confirm = useConfirm();

    async function destroy() {
        const confirmed = await confirm({
            title: trash ? t('Permanently delete "{name}"?', { name }) : t('Move "{name}" to trash?', { name }),
            description: trash
                ? t("This can't be undone.")
                : t('You can restore it later from the trash.'),
            confirmLabel: trash ? t('Delete forever') : t('Move to trash'),
            destructive: true,
        });
        if (!confirmed) return;
        router.delete(trash ? `${href}/force` : href, { preserveScroll: true });
    }

    async function restore() {
        const confirmed = await confirm({
            title: t('Restore "{name}"?', { name }),
            description: t('It will appear in the list again.'),
            confirmLabel: t('Restore'),
        });
        if (!confirmed) return;
        router.post(`${href}/restore`, {}, { preserveScroll: true });
    }

    if (trash) {
        return (
            <div className="flex gap-2">
                {canDelete && (
                    <>
                        <Button size="sm" variant="outline" onClick={restore}>
                            {t('Restore')}
                        </Button>
                        <Button size="sm" variant="destructive" onClick={destroy}>
                            {t('Delete forever')}
                        </Button>
                    </>
                )}
            </div>
        );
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
