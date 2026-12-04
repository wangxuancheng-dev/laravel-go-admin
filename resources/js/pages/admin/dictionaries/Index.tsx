import { Link } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { Pagination } from '@/components/pagination';
import { RecordActions } from '@/components/record-actions';
import { Button } from '@/components/ui/button';
import { Page } from '@/components/page';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';
import type { Paginator } from '@/types';

type Dictionary = {
    id: number;
    code: string;
    name: string;
    description?: string | null;
};

const column = createColumnHelper<Dictionary>();

export default function DictionariesIndex({ dictionaries }: { dictionaries: Paginator<Dictionary> }) {
    const t = useT();
    const base = useBase();
    const can = useCan();
    const canManage = can('dictionaries.manage');

    const columns = useMemo(
        () => [
            column.accessor('code', {
                header: t('Code'),
                cell: (info) => (
                    <Link
                        href={`${base}/dictionaries/${info.row.original.id}`}
                        className="font-mono text-xs underline-offset-4 hover:underline"
                    >
                        {info.getValue()}
                    </Link>
                ),
            }),
            column.accessor('name', { header: t('Name') }),
            column.accessor('description', {
                header: t('Description'),
                cell: (info) => info.getValue() || '-',
            }),
            ...(canManage
                ? [
                      column.display({
                          id: 'actions',
                          header: t('Actions'),
                          cell: ({ row }) => (
                              <RecordActions
                                  href={`${base}/dictionaries/${row.original.id}`}
                                  name={row.original.name}
                                  canEdit
                                  canDelete
                              />
                          ),
                      }),
                  ]
                : []),
        ],
        [t, base, canManage],
    );

    return (
        <Page
            title={t('Dictionaries')}
            actions={
                canManage && (
                    <Button asChild>
                        <Link href={`${base}/dictionaries/create`}>{t('New dictionary')}</Link>
                    </Button>
                )
            }
        >
            <DataTable columns={columns} data={dictionaries.data ?? []} />
            <Pagination paginator={dictionaries} />
        </Page>
    );
}
