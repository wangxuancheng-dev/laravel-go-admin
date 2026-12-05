import { Link, router, usePage } from '@inertiajs/react';
import { createColumnHelper, type RowSelectionState } from '@tanstack/react-table';
import { useMemo, useState } from 'react';

import { BulkBar } from '@/components/bulk-bar';
import { useConfirm } from '@/components/confirm-dialog';
import { DataTable } from '@/components/data-table';
import { FilterField, filterSelectClass, ListFilters } from '@/components/list-filters';
import { Pagination } from '@/components/pagination';
import { RecordActions } from '@/components/record-actions';
import { TrashToggle } from '@/components/trash-toggle';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Page } from '@/components/page';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { listEmptyMessage, useListQuery } from '@/lib/list-query';
import { useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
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
    const confirm = useConfirm();
    const { busy, confirmThen } = useVisitLock();
    const selectable = !trash && (canEdit || canDelete);
    const [rowSelection, setRowSelection] = useState<RowSelectionState>({});
    const selectedIds = Object.keys(rowSelection)
        .filter((id) => rowSelection[id])
        .map(Number);
    const list = useListQuery(
        '/articles',
        { q, published, sort, dir },
        {
            sortable: SORTABLE,
            fixed: { trash: trash ? '1' : undefined },
            onVisit: () => setRowSelection({}),
        },
    );

    async function bulkPublish(next: boolean) {
        await confirmThen(
            () =>
                confirm({
                    title: next
                        ? t('Publish {count} selected articles?', {
                              count: selectedIds.length,
                          })
                        : t('Unpublish {count} selected articles?', {
                              count: selectedIds.length,
                          }),
                    confirmLabel: next ? t('Publish') : t('Unpublish'),
                }),
            (opts) => router.post('/articles/bulk-publish', { ids: selectedIds, published: next }, opts),
            { onSuccess: () => setRowSelection({}) },
        );
    }

    async function bulkTrash() {
        await confirmThen(
            () =>
                confirm({
                    title: t('Move {count} selected articles to trash?', {
                        count: selectedIds.length,
                    }),
                    description: t('You can restore them later from the trash.'),
                    confirmLabel: t('Move to trash'),
                    destructive: true,
                }),
            (opts) => router.post('/articles/bulk-destroy', { ids: selectedIds }, opts),
            { onSuccess: () => setRowSelection({}) },
        );
    }

    const columns = useMemo(
        () => [
            column.accessor('id', { header: t('ID'), enableSorting: true }),
            column.accessor('title', {
                header: t('Title'),
                enableSorting: true,
                cell: ({ row }) => {
                    const mine = manageAll || row.original.user_id === userId;
                    return canEdit && mine && !trash ? (
                        <Link
                            href={`/articles/${row.original.id}/edit`}
                            className="font-medium underline-offset-4 hover:underline"
                        >
                            {row.original.title}
                        </Link>
                    ) : (
                        <span className="font-medium">{row.original.title}</span>
                    );
                },
            }),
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
                {selectable && (
                    <BulkBar count={selectedIds.length} onClear={() => setRowSelection({})}>
                        {canEdit && (
                            <>
                                <Button size="sm" variant="outline" disabled={busy} onClick={() => bulkPublish(true)}>
                                    {t('Publish')}
                                </Button>
                                <Button size="sm" variant="outline" disabled={busy} onClick={() => bulkPublish(false)}>
                                    {t('Unpublish')}
                                </Button>
                            </>
                        )}
                        {canDelete && (
                            <Button size="sm" variant="destructive" disabled={busy} onClick={bulkTrash}>
                                {t('Move to trash')}
                            </Button>
                        )}
                    </BulkBar>
                )}
                <DataTable
                    columns={columns}
                    data={articles.data}
                    getRowId={(row) => String(row.id)}
                    enableRowSelection={selectable ? (row) => manageAll || row.original.user_id === userId : undefined}
                    rowSelection={selectable ? rowSelection : undefined}
                    onRowSelectionChange={selectable ? setRowSelection : undefined}
                    loading={list.pending}
                    {...list.tableSort}
                    empty={listEmptyMessage(t, list, { trash, empty: t('No articles.') })}
                    emptyAction={
                        list.active.length === 0 && !trash && can('articles.create') ? (
                            <Button asChild size="sm">
                                <Link href="/articles/create">{t('New article')}</Link>
                            </Button>
                        ) : undefined
                    }
                />
                <Pagination paginator={articles} />
            </div>
        </Page>
    );
}
