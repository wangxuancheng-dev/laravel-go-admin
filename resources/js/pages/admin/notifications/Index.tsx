import { router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

type NotificationItem = {
    id: number;
    type: string;
    title: string;
    body: string;
    read_at: string | null;
    created_at: string;
};

const columnHelper = createColumnHelper<NotificationItem>();

export default function NotificationsIndex({ notifications }: { notifications: NotificationItem[] }) {
    const t = useT();
    const base = useBase();
    const formatDateTime = useFormatDateTime();
    const { busy, run } = useVisitLock();

    const columns = useMemo(
        () => [
            columnHelper.accessor('title', {
                header: t('Title'),
                cell: (info) => t(info.getValue()),
            }),
            columnHelper.accessor('body', {
                header: t('Message'),
                cell: (info) => (
                    <span className="line-clamp-2 text-sm text-zinc-600 dark:text-zinc-400">{t(info.getValue())}</span>
                ),
            }),
            columnHelper.accessor('read_at', {
                header: t('Status'),
                cell: (info) => (
                    <Badge variant={info.getValue() ? 'secondary' : 'success'}>
                        {info.getValue() ? t('Read') : t('Unread')}
                    </Badge>
                ),
            }),
            columnHelper.accessor('created_at', {
                header: t('Time'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            columnHelper.display({
                id: 'actions',
                header: t('Actions'),
                cell: ({ row }) =>
                    row.original.read_at ? null : (
                        <Button
                            size="sm"
                            variant="outline"
                            disabled={busy}
                            onClick={() =>
                                run((opts) => router.post(`${base}/notifications/${row.original.id}/read`, {}, opts))
                            }
                        >
                            {t('Mark read')}
                        </Button>
                    ),
            }),
        ],
        [base, busy, formatDateTime, run, t],
    );

    return (
        <Page
            title={t('Notifications')}
            actions={
                <Button
                    variant="outline"
                    disabled={busy}
                    onClick={() => run((opts) => router.post(`${base}/notifications/read-all`, {}, opts))}
                >
                    {t('Mark all read')}
                </Button>
            }
        >
            <DataTable columns={columns} data={notifications} />
        </Page>
    );
}
