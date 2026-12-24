import { router } from '@inertiajs/react';

import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

export type Block = {
    id: number;
    visitor_name: string;
    visitor_ip: string | null;
    created_at: string;
    user?: { id: number; name: string };
};

/** Visitors agents blocked from the chat, each of whom can be let back in. */
export function BlockedVisitors({ blocks, editable }: { blocks: Block[]; editable: boolean }) {
    const t = useT();
    const base = useBase();
    const formatDateTime = useFormatDateTime();
    const { busy, confirmThen } = useVisitLock();

    if (blocks.length === 0) return null;

    async function unblock(block: Block) {
        await confirmThen(
            { title: t('Unblock {name}?', { name: block.visitor_name }), confirmLabel: t('Unblock') },
            (opts) => router.delete(`${base}/support/blocks/${block.id}`, { ...opts, preserveScroll: true }),
        );
    }

    return (
        <Card>
            <CardHeader>
                <CardTitle>{t('Blocked visitors')}</CardTitle>
            </CardHeader>
            <CardContent>
                <Table>
                    <TableHeader>
                        <TableRow>
                            <TableHead>{t('Visitor')}</TableHead>
                            <TableHead>{t('IP address')}</TableHead>
                            <TableHead>{t('Blocked by')}</TableHead>
                            <TableHead>{t('Blocked at')}</TableHead>
                            {editable ? <TableHead className="w-24" /> : null}
                        </TableRow>
                    </TableHeader>
                    <TableBody>
                        {blocks.map((block) => (
                            <TableRow key={block.id}>
                                <TableCell>{block.visitor_name}</TableCell>
                                <TableCell>{block.visitor_ip ?? '—'}</TableCell>
                                <TableCell>{block.user?.name ?? '—'}</TableCell>
                                <TableCell>{formatDateTime(block.created_at)}</TableCell>
                                {editable ? (
                                    <TableCell className="text-right">
                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            disabled={busy}
                                            onClick={() => unblock(block)}
                                        >
                                            {t('Unblock')}
                                        </Button>
                                    </TableCell>
                                ) : null}
                            </TableRow>
                        ))}
                    </TableBody>
                </Table>
            </CardContent>
        </Card>
    );
}
