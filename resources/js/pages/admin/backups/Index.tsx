import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { formatBytes, useFormatDateTime, useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';

type Backup = { name: string; size: number; created_at: string };

const column = createColumnHelper<Backup>();

export default function BackupsIndex({ backups, keep }: { backups: Backup[]; keep: number }) {
    const t = useT();
    const base = useBase();
    const formatDateTime = useFormatDateTime();

    const columns = useMemo(
        () => [
            column.accessor('created_at', {
                header: t('Created'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            column.accessor('size', {
                header: t('Size'),
                cell: (info) => formatBytes(info.getValue()),
            }),
            column.display({
                id: 'actions',
                header: t('Actions'),
                cell: ({ row }) => (
                    <Button asChild variant="outline" size="sm">
                        <a href={`${base}/backups/${encodeURIComponent(row.original.name)}/download`}>
                            {t('Download')}
                        </a>
                    </Button>
                ),
            }),
        ],
        [base, formatDateTime, t],
    );

    return (
        <Page title={t('Backups')}>
            <div className="space-y-4">
                {keep > 0 ? (
                    <p className="text-sm text-zinc-600 dark:text-zinc-400">
                        {t('Your plan keeps the latest {count} backups.', { count: keep })}
                    </p>
                ) : null}
                <DataTable columns={columns} data={backups} empty={t('No backups yet.')} />
            </div>
        </Page>
    );
}
