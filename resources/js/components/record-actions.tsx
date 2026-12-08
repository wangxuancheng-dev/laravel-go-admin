import { Link, router } from '@inertiajs/react';
import { MoreHorizontal } from 'lucide-react';
import type { ReactNode } from 'react';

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
import { useVisitLock } from '@/lib/visit-lock';

type RecordActionsProps = {
    href: string;
    name: string;
    canEdit?: boolean;
    canDelete?: boolean;
    /** Defaults to canDelete. Use when restore should stay available while force-delete is blocked. */
    canRestore?: boolean;
    trash?: boolean;
    /** When delete is blocked, still show the menu with this disabled label. */
    deleteBlockedReason?: string;
    /** Extra items for a live record, shown between Edit and Delete. */
    children?: ReactNode;
};

function recordActionsEmpty({
    canEdit = true,
    canDelete = true,
    canRestore,
    deleteBlockedReason,
    children,
}: Pick<RecordActionsProps, 'canEdit' | 'canDelete' | 'canRestore' | 'deleteBlockedReason' | 'children'>) {
    const restoreAllowed = canRestore ?? canDelete;
    return !canEdit && !canDelete && !restoreAllowed && !deleteBlockedReason && !children;
}

export function RecordActions({
    href,
    name,
    canEdit = true,
    canDelete = true,
    canRestore,
    trash = false,
    deleteBlockedReason,
    children,
}: RecordActionsProps) {
    const t = useT();
    const confirm = useConfirm();
    const { busy, confirmThen } = useVisitLock();
    const restoreAllowed = canRestore ?? canDelete;

    async function destroy() {
        await confirmThen(
            () =>
                confirm({
                    title: trash ? t('Permanently delete "{name}"?', { name }) : t('Move "{name}" to trash?', { name }),
                    description: trash ? t("This can't be undone.") : t('You can restore it later from the trash.'),
                    confirmLabel: trash ? t('Delete forever') : t('Move to trash'),
                    destructive: true,
                }),
            (opts) => router.delete(trash ? `${href}/force` : href, opts),
        );
    }

    async function restore() {
        await confirmThen(
            () =>
                confirm({
                    title: t('Restore "{name}"?', { name }),
                    description: t('It will appear in the list again.'),
                    confirmLabel: t('Restore'),
                }),
            (opts) => router.post(`${href}/restore`, {}, opts),
        );
    }

    if (recordActionsEmpty({ canEdit, canDelete, canRestore, deleteBlockedReason, children })) return null;

    return (
        <DropdownMenu>
            <DropdownMenuTrigger asChild>
                <Button size="sm" variant="outline" disabled={busy} aria-label={t('Actions')}>
                    <MoreHorizontal className="h-4 w-4" />
                </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
                {trash ? (
                    <>
                        {restoreAllowed ? (
                            <DropdownMenuItem
                                disabled={busy}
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
                                {restoreAllowed ? <DropdownMenuSeparator /> : null}
                                <DropdownMenuItem
                                    destructive
                                    disabled={busy}
                                    onSelect={(event) => {
                                        event.preventDefault();
                                        void destroy();
                                    }}
                                >
                                    {t('Delete forever')}
                                </DropdownMenuItem>
                            </>
                        ) : deleteBlockedReason ? (
                            <>
                                {restoreAllowed ? <DropdownMenuSeparator /> : null}
                                <DropdownMenuItem disabled>{deleteBlockedReason}</DropdownMenuItem>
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
                        {children}
                        {canDelete ? (
                            <>
                                {canEdit || children ? <DropdownMenuSeparator /> : null}
                                <DropdownMenuItem
                                    destructive
                                    disabled={busy}
                                    onSelect={(event) => {
                                        event.preventDefault();
                                        void destroy();
                                    }}
                                >
                                    {t('Delete')}
                                </DropdownMenuItem>
                            </>
                        ) : deleteBlockedReason ? (
                            <>
                                {canEdit || children ? <DropdownMenuSeparator /> : null}
                                <DropdownMenuItem disabled>{deleteBlockedReason}</DropdownMenuItem>
                            </>
                        ) : null}
                    </>
                )}
            </DropdownMenuContent>
        </DropdownMenu>
    );
}

RecordActions.isEmpty = (props: RecordActionsProps) => recordActionsEmpty(props);
