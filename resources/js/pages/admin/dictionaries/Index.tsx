import { Link } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { ListFilters } from '@/components/list-filters';
import { Pagination } from '@/components/pagination';
import { RecordActions } from '@/components/record-actions';
import { TrashToggle } from '@/components/trash-toggle';
import { Button } from '@/components/ui/button';
import { Page } from '@/components/page';
import { useT } from '@/lib/i18n';
import { useListQuery } from '@/lib/list-query';
import { useBase, useCan } from '@/lib/utils';
import type { Paginator } from '@/types';

type Dictionary = {
    id: number;
    code: string;
    name: string;
    description?: string | null;
};

const column = createColumnHelper<Dictionary>();

export default function DictionariesIndex({
    dictionaries,
    trash = false,
    q = '',
    sort = 'code',
    dir = 'asc',
}: {
    dictionaries: Paginator<Dictionary>;
    trash?: boolean;
    q?: string;
    sort?: string;
    dir?: string;
}) {
    const t = useT();
    const base = useBase();
    const can = useCan();
    const canManage = can('dictionaries.manage');
    const list = useListQuery(
        `${base}/dictionaries`,
        { q, sort, dir },
        {
            defaultSort: { column: 'code', dir: 'asc' },
            sortable: ['code', 'name', 'created_at'],
            fixed: { trash: trash ? '1' : undefined },
        },
    );

    const columns = useMemo(
        () => [
            column.accessor('code', {
                header: t('Code'),
                cell: (info) =>
                    trash ? (
                        <span className="font-mono text-xs">{info.getValue()}</span>
                    ) : (
                        <Link
                            href={`${base}/dictionaries/${info.row.original.id}`}
                            className="font-mono text-xs underline-offset-4 hover:underline"
                        >
                            {info.getValue()}
                        </Link>
                    ),
            }),
            column.accessor('name', {
                header: t('Name'),
                cell: ({ row }) =>
                    trash ? (
                        <span className="font-medium">{row.original.name}</span>
                    ) : (
                        <Link
                            href={`${base}/dictionaries/${row.original.id}`}
                            className="font-medium underline-offset-4 hover:underline"
                        >
                            {row.original.name}
                        </Link>
                    ),
            }),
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
                                  canEdit={!trash}
                                  canDelete
                                  trash={trash}
                              />
                          ),
                      }),
                  ]
                : []),
        ],
        [t, base, canManage, trash],
    );

    return (
        <Page
            title={trash ? t('Dictionaries trash') : t('Dictionaries')}
            actions={
                <div className="flex gap-2">
                    {canManage && <TrashToggle href={`${base}/dictionaries`} trash={trash} params={list.params} />}
                    {canManage && !trash && (
                        <Button asChild>
                            <Link href={`${base}/dictionaries/create`}>{t('New dictionary')}</Link>
                        </Button>
                    )}
                </div>
            }
        >
            <div className="space-y-4">
                <ListFilters list={list} search="q" searchPlaceholder={t('Code or name')} />
                <DataTable
                    columns={columns}
                    data={dictionaries.data ?? []}
                    loading={list.pending}
                    {...list.tableSort}
                    empty={
                        list.active.length > 0
                            ? t('No results match your filters.')
                            : trash
                              ? t('Trash is empty.')
                              : t('No dictionaries.')
                    }
                    emptyAction={
                        list.active.length === 0 && !trash && canManage ? (
                            <Button asChild size="sm">
                                <Link href={`${base}/dictionaries/create`}>{t('New dictionary')}</Link>
                            </Button>
                        ) : undefined
                    }
                />
                <Pagination paginator={dictionaries} />
            </div>
        </Page>
    );
}
