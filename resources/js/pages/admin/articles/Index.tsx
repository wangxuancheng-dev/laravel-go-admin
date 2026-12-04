import { Link, usePage } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { FilterField, filterSelectClass, ListFilters } from '@/components/list-filters';
import { Pagination } from '@/components/pagination';
import { RecordActions } from '@/components/record-actions';
import { TrashToggle } from '@/components/trash-toggle';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Page } from '@/components/page';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useListQuery } from '@/lib/list-query';
import { useCan } from '@/lib/utils';
import type { Article, Paginator, SharedProps } from '@/types';

const column = createColumnHelper<Article>();
const SORTABLE = ['id', 'title', 'slug', 'published', 'updated_at'];

export default function ArticlesIndex({
    articles,
    manage_all: manageAll,
    trash = false,
    q = '',
    published = '',
    sort = 'id',
    dir = 'desc',
}: {
    articles: Paginator<Article>;
    manage_all: boolean;
    trash?: boolean;
    q?: string;
    published?: string;
    sort?: string;
    dir?: string;
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const can = useCan();
    const userId = usePage<SharedProps>().props.auth.user?.id;
    const canEdit = can('articles.update');
    const canDelete = can('articles.delete');
    const list = useListQuery(
        '/articles',
        { q, published, sort, dir },
        { sortable: SORTABLE, fixed: { trash: trash ? '1' : undefined } },
    );

    const columns = useMemo(
        () => [
            column.accessor('id', { header: t('ID'), enableSorting: true }),
            column.accessor('title', { header: t('Title'), enableSorting: true }),
            column.accessor('slug', {
                header: t('Slug'),
                enableSorting: true,
                cell: (info) => <span className="font-mono text-xs">{info.getValue()}</span>,
            }),
            column.accessor((row) => row.user?.name ?? '-', {
                id: 'author',
                header: t('Author'),
                enableSorting: false,
            }),
            column.accessor('published', {
                header: t('Status'),
                enableSorting: true,
                cell: (info) => (
                    <Badge variant={info.getValue() ? 'success' : 'secondary'}>
                        {info.getValue() ? t('Published') : t('Draft')}
                    </Badge>
                ),
            }),
            column.accessor('updated_at', {
                header: t('Updated'),
                enableSorting: true,
                cell: (info) => formatDateTime(info.getValue()),
            }),
            ...(canEdit || canDelete
                ? [
                      column.display({
                          id: 'actions',
                          enableSorting: false,
                          header: t('Actions'),
                          cell: ({ row }) => {
                              const mine = manageAll || row.original.user_id === userId;
                              return (
                                  <RecordActions
                                      href={`/articles/${row.original.id}`}
                                      name={row.original.title}
                                      canEdit={canEdit && mine && !trash}
                                      canDelete={canDelete && mine}
                                      trash={trash}
                                  />
                              );
                          },
                      }),
                  ]
                : []),
        ],
        [t, formatDateTime, canEdit, canDelete, manageAll, userId, trash],
    );

    return (
        <Page
            title={trash ? t('Articles trash') : t('Articles')}
            actions={
                <div className="flex gap-2">
                    {(canEdit || canDelete) && <TrashToggle href="/articles" trash={trash} params={list.params} />}
                    {can('articles.create') && !trash && (
                        <Button asChild>
                            <Link href="/articles/create">{t('New article')}</Link>
                        </Button>
                    )}
                </div>
            }
        >
            <div className="space-y-4">
                <ListFilters
                    list={list}
                    search="q"
                    searchPlaceholder={t('Title or slug')}
                    fields={{
                        published: {
                            label: t('Status'),
                            display: (value) => (value === '1' ? t('Published') : t('Draft')),
                        },
                    }}
                >
                    <FilterField id="published" label={t('Status')}>
                        <select
                            id="published"
                            className={filterSelectClass}
                            value={list.values.published}
                            onChange={(e) => list.set({ published: e.target.value })}
                        >
                            <option value="">{t('All statuses')}</option>
                            <option value="1">{t('Published')}</option>
                            <option value="0">{t('Draft')}</option>
                        </select>
                    </FilterField>
                </ListFilters>
                <DataTable
                    columns={columns}
                    data={articles.data}
                    {...list.tableSort}
                    empty={
                        list.active.length > 0
                            ? t('No results match your filters.')
                            : trash
                              ? t('Trash is empty.')
                              : t('No articles.')
                    }
                />
                <Pagination paginator={articles} />
            </div>
        </Page>
    );
}
