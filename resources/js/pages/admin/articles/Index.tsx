import { Link, router, usePage } from '@inertiajs/react';
import { createColumnHelper, type RowSelectionState } from '@tanstack/react-table';
import { ExternalLink, FolderCog } from 'lucide-react';
import { useMemo, useState } from 'react';

import { ArticleCategoriesDialog } from '@/components/article-categories-dialog';
import { BulkBar } from '@/components/bulk-bar';
import { DataTable } from '@/components/data-table';
import { Combobox } from '@/components/combobox';
import { FilterField, ListFilters } from '@/components/list-filters';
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
import type { Article, ArticleCategory, Paginator, SharedProps } from '@/types';

const column = createColumnHelper<Article>();
const noCategories: ArticleCategory[] = [];

export default function ArticlesIndex({
    articles,
    manage_all: manageAll,
    public_url: publicURL,
    trash = false,
    q = '',
    published = '',
    category = '',
    categories = noCategories,
}: {
    articles: Paginator<Article>;
    manage_all: boolean;
    /** Where visitors read an article, ending before its id. */
    public_url: string;
    trash?: boolean;
    q?: string;
    published?: string;
    /** A category id, "none" for uncategorized articles, or "" for all. */
    category?: string;
    categories?: ArticleCategory[];
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const can = useCan();
    const userId = usePage<SharedProps>().props.auth.user?.id;
    const canEdit = can('articles.update');
    const canDelete = can('articles.delete');
    const { busy, run, confirmThen } = useVisitLock();
    const selectable = !trash && (canEdit || canDelete);
    const [categoriesOpen, setCategoriesOpen] = useState(false);
    const [rowSelection, setRowSelection] = useState<RowSelectionState>({});
    const selectedIds = Object.keys(rowSelection)
        .filter((id) => rowSelection[id])
        .map(Number);
    const list = useListQuery(
        '/admin/articles',
        { q, published, category },
        {
            fixed: { trash: trash ? '1' : undefined },
            onVisit: () => setRowSelection({}),
        },
    );

    async function bulkPublish(next: boolean) {
        await confirmThen(
            {
                title: next
                    ? t('Publish {count} selected articles?', {
                          count: selectedIds.length,
                      })
                    : t('Unpublish {count} selected articles?', {
                          count: selectedIds.length,
                      }),
                confirmLabel: next ? t('Publish') : t('Unpublish'),
            },
            (opts) => router.post('/admin/articles/bulk-publish', { ids: selectedIds, published: next }, opts),
            { onSuccess: () => setRowSelection({}) },
        );
    }

    function bulkCategorize(value: string) {
        run(
            (opts) =>
                router.post(
                    '/admin/articles/bulk-categorize',
                    { ids: selectedIds, category_id: value === 'none' ? null : Number(value) },
                    opts,
                ),
            { onSuccess: () => setRowSelection({}) },
        );
    }

    async function bulkTrash() {
        await confirmThen(
            {
                title: t('Move {count} selected articles to trash?', {
                    count: selectedIds.length,
                }),
                description: t('You can restore them later from the trash.'),
                confirmLabel: t('Move to trash'),
                destructive: true,
            },
            (opts) => router.post('/admin/articles/bulk-destroy', { ids: selectedIds }, opts),
            { onSuccess: () => setRowSelection({}) },
        );
    }

    const columns = useMemo(
        () => [
            column.accessor('id', { header: t('ID') }),
            column.accessor('title', {
                header: t('Title'),
                cell: ({ row }) => {
                    const mine = manageAll || row.original.user_id === userId;
                    const title =
                        canEdit && mine && !trash ? (
                            <Link
                                href={`/admin/articles/${row.original.id}/edit`}
                                className="font-medium underline-offset-4 hover:underline"
                            >
                                {row.original.title}
                            </Link>
                        ) : (
                            <span className="font-medium">{row.original.title}</span>
                        );
                    if (!row.original.published || trash) return title;
                    return (
                        <span className="inline-flex items-center gap-1.5">
                            {title}
                            <a
                                href={`${publicURL}${row.original.id}`}
                                target="_blank"
                                rel="noreferrer"
                                title={t('View on site')}
                                aria-label={t('View on site')}
                                className="text-zinc-400 hover:text-zinc-900 dark:hover:text-zinc-50"
                            >
                                <ExternalLink className="size-3.5" />
                            </a>
                        </span>
                    );
                },
            }),
            column.accessor((row) => row.category?.name ?? '', {
                id: 'category',
                header: t('Category'),
                cell: (info) =>
                    info.getValue() || <span className="text-zinc-400 dark:text-zinc-500">{t('Uncategorized')}</span>,
            }),
            column.accessor((row) => row.user?.name ?? '-', {
                id: 'author',
                header: t('Author'),
            }),
            column.accessor('published', {
                header: t('Status'),
                cell: (info) => (
                    <Badge variant={info.getValue() ? 'success' : 'secondary'}>
                        {info.getValue() ? t('Published') : t('Draft')}
                    </Badge>
                ),
            }),
            column.accessor('updated_at', {
                header: t('Updated'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            ...(canEdit || canDelete
                ? [
                      column.display({
                          id: 'actions',
                          header: t('Actions'),
                          cell: ({ row }) => {
                              const mine = manageAll || row.original.user_id === userId;
                              return (
                                  <RecordActions
                                      href={`/admin/articles/${row.original.id}`}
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
        [t, formatDateTime, canEdit, canDelete, manageAll, userId, trash, publicURL],
    );

    return (
        <Page
            title={trash ? t('Articles trash') : t('Articles')}
            actions={
                <div className="flex gap-2">
                    {can('articles.categories') && !trash && (
                        <Button type="button" variant="outline" onClick={() => setCategoriesOpen(true)}>
                            <FolderCog className="h-4 w-4" />
                            {t('Categories')}
                        </Button>
                    )}
                    {(canEdit || canDelete) && (
                        <TrashToggle href="/admin/articles" trash={trash} params={list.params} />
                    )}
                    {can('articles.create') && !trash && (
                        <Button asChild>
                            <Link href="/admin/articles/create">{t('New article')}</Link>
                        </Button>
                    )}
                </div>
            }
        >
            <div className="space-y-2">
                <ListFilters
                    list={list}
                    search="q"
                    searchPlaceholder={t('Title starts with…')}
                    fields={{
                        published: {
                            label: t('Status'),
                            display: (value) => (value === '1' ? t('Published') : t('Draft')),
                        },
                        category: {
                            label: t('Category'),
                            display: (value) =>
                                value === 'none'
                                    ? t('Uncategorized')
                                    : (categories.find((c) => String(c.id) === value)?.name ?? value),
                        },
                    }}
                >
                    <FilterField id="category" label={t('Category')}>
                        <Combobox
                            id="category"
                            className="h-8 min-h-8 w-full sm:w-44"
                            clearable
                            placeholder={t('All categories')}
                            options={[
                                { value: 'none', label: t('Uncategorized') },
                                ...categories.map((c) => ({ value: String(c.id), label: c.name })),
                            ]}
                            value={list.values.category}
                            onChange={(category) => list.set({ category })}
                        />
                    </FilterField>
                    <FilterField id="published" label={t('Status')}>
                        <Combobox
                            id="published"
                            className="h-8 min-h-8 w-full sm:w-40"
                            clearable
                            placeholder={t('All statuses')}
                            options={[
                                { value: '1', label: t('Published') },
                                { value: '0', label: t('Draft') },
                            ]}
                            value={list.values.published}
                            onChange={(published) => list.set({ published })}
                        />
                    </FilterField>
                </ListFilters>
                <DataTable
                    columns={columns}
                    data={articles.data}
                    getRowId={(row) => String(row.id)}
                    columnSettingsKey="articles"
                    onRefresh={list.refresh}
                    enableRowSelection={selectable ? (row) => manageAll || row.original.user_id === userId : undefined}
                    rowSelection={selectable ? rowSelection : undefined}
                    onRowSelectionChange={selectable ? setRowSelection : undefined}
                    loading={list.pending}
                    empty={listEmptyMessage(t, list, { trash, empty: t('No articles.') })}
                    emptyAction={
                        list.active.length === 0 && !trash && can('articles.create') ? (
                            <Button asChild size="sm">
                                <Link href="/admin/articles/create">{t('New article')}</Link>
                            </Button>
                        ) : undefined
                    }
                    toolbarStart={
                        selectable ? (
                            <BulkBar inline count={selectedIds.length} onClear={() => setRowSelection({})}>
                                {canEdit && (
                                    <>
                                        {categories.length > 0 && (
                                            <Combobox
                                                className="h-8 min-h-8 w-full sm:w-44"
                                                disabled={busy}
                                                placeholder={t('Move to category…')}
                                                options={[
                                                    { value: 'none', label: t('Uncategorized') },
                                                    ...categories.map((c) => ({ value: String(c.id), label: c.name })),
                                                ]}
                                                value=""
                                                onChange={(value) => {
                                                    if (value) bulkCategorize(value);
                                                }}
                                            />
                                        )}
                                        <Button
                                            size="sm"
                                            variant="outline"
                                            disabled={busy}
                                            onClick={() => bulkPublish(true)}
                                        >
                                            {t('Publish')}
                                        </Button>
                                        <Button
                                            size="sm"
                                            variant="outline"
                                            disabled={busy}
                                            onClick={() => bulkPublish(false)}
                                        >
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
                        ) : undefined
                    }
                />
                <Pagination paginator={articles} />
            </div>
            <ArticleCategoriesDialog categories={categories} open={categoriesOpen} onOpenChange={setCategoriesOpen} />
        </Page>
    );
}
