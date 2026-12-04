import { Link, router } from '@inertiajs/react';
import { MoreHorizontal } from 'lucide-react';

import { useConfirm } from '@/components/confirm-dialog';
import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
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
            description: trash ? t("This can't be undone.") : t('You can restore it later from the trash.'),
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

    if (!canEdit && !canDelete) return null;

    return (
        <DropdownMenu>
            <DropdownMenuTrigger asChild>
                <Button size="sm" variant="outline" aria-label={t('Actions')}>
                    <MoreHorizontal className="h-4 w-4" />
                </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
                {trash ? (
                    <>
                        {canDelete ? (
                            <DropdownMenuItem
                                onSelect={(event) => {
                                    event.preventDefault();
                                    void restore();
                                }}
                            >
                                {t('Restore')}
                            </DropdownMenuItem>
                        ) : null}
                        {canDelete ? (
                            <>
                                <DropdownMenuSeparator />
                                <DropdownMenuItem
                                    destructive
                                    onSelect={(event) => {
                                        event.preventDefault();
                                        void destroy();
                                    }}
                                >
                                    {t('Delete forever')}
                                </DropdownMenuItem>
                            </>
                        ) : null}
                    </>
                ) : (
                    <>
                        {canEdit ? (
                            <DropdownMenuItem asChild>
                                <Link href={`${href}/edit`}>{t('Edit')}</Link>
                            </DropdownMenuItem>
                        ) : null}
                        {canDelete ? (
                            <>
                                {canEdit ? <DropdownMenuSeparator /> : null}
                                <DropdownMenuItem
                                    destructive
                                    onSelect={(event) => {
                                        event.preventDefault();
                                        void destroy();
                                    }}
                                >
                                    {t('Delete')}
                                </DropdownMenuItem>
                            </>
                        ) : null}
                    </>
                )}
            </DropdownMenuContent>
        </DropdownMenu>
    );
}
