import { Link, router, usePage } from '@inertiajs/react';
import { createColumnHelper, type OnChangeFn, type SortingState } from '@tanstack/react-table';
import { useMemo, useState, type FormEvent } from 'react';

import { DataTable } from '@/components/data-table';
import { Pagination } from '@/components/pagination';
import { RecordActions } from '@/components/record-actions';
import { TrashToggle } from '@/components/trash-toggle';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Page } from '@/components/page';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';
import type { Article, Paginator, SharedProps } from '@/types';

const column = createColumnHelper<Article>();
const SORTABLE = new Set(['id', 'title', 'slug', 'published', 'updated_at']);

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
    const [search, setSearch] = useState(q);
    const [status, setStatus] = useState(published);

    const filterParams = useMemo(
        () => ({
            q: search.trim() || undefined,
            published: status || undefined,
            sort: sort !== 'id' || dir !== 'desc' ? sort : undefined,
            dir: sort !== 'id' || dir !== 'desc' ? dir : undefined,
        }),
        [search, status, sort, dir],
    );

    const sorting = useMemo<SortingState>(
        () => [{ id: SORTABLE.has(sort) ? sort : 'id', desc: dir !== 'asc' }],
        [sort, dir],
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

    function visit(extra: Record<string, string | undefined> = {}) {
        router.get(
            '/articles',
            {
                q: search.trim() || undefined,
                published: status || undefined,
                trash: trash || undefined,
                ...extra,
            },
            { preserveState: true },
        );
    }

    function applyFilter(event: FormEvent) {
        event.preventDefault();
        visit({ sort, dir });
    }

    function clearFilter() {
        setSearch('');
        setStatus('');
        router.get('/articles', { trash: trash || undefined }, { preserveState: true });
    }

    const onSortingChange: OnChangeFn<SortingState> = (updater) => {
        const next = typeof updater === 'function' ? updater(sorting) : updater;
        const first = next[0];
        visit({
            sort: first && SORTABLE.has(first.id) ? first.id : 'id',
            dir: first?.desc === false ? 'asc' : 'desc',
        });
    };

    return (
        <Page
            title={trash ? t('Articles trash') : t('Articles')}
            actions={
                <div className="flex gap-2">
                    {(canEdit || canDelete) && <TrashToggle href="/articles" trash={trash} params={filterParams} />}
                    {can('articles.create') && !trash && (
                        <Button asChild>
                            <Link href="/articles/create">{t('New article')}</Link>
                        </Button>
                    )}
                </div>
            }
        >
            <div className="space-y-4">
                <form className="flex flex-wrap items-end gap-3" onSubmit={applyFilter}>
                    <div className="space-y-1">
                        <Label htmlFor="q">{t('Search')}</Label>
                        <Input
                            id="q"
                            type="search"
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                            placeholder={t('Title or slug')}
                            className="w-56"
                        />
                    </div>
                    <div className="space-y-1">
                        <Label htmlFor="published">{t('Status')}</Label>
                        <select
                            id="published"
                            className="flex h-9 min-w-36 rounded-md border border-zinc-200 bg-white px-3 text-sm"
                            value={status}
                            onChange={(e) => setStatus(e.target.value)}
                        >
                            <option value="">{t('All statuses')}</option>
                            <option value="1">{t('Published')}</option>
                            <option value="0">{t('Draft')}</option>
                        </select>
                    </div>
                    <Button type="submit" size="sm">
                        {t('Filter')}
                    </Button>
                    <Button type="button" size="sm" variant="outline" onClick={clearFilter}>
                        {t('Clear')}
                    </Button>
                </form>
                <DataTable
                    columns={columns}
                    data={articles.data}
                    sorting={sorting}
                    onSortingChange={onSortingChange}
                    empty={
                        q || published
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
