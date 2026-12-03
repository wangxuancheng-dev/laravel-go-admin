import { Link, usePage } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { Pagination } from '@/components/pagination';
import { RecordActions } from '@/components/record-actions';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Page } from '@/components/page';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';
import type { Article, Paginator, SharedProps } from '@/types';

const column = createColumnHelper<Article>();

export default function ArticlesIndex({
    articles,
    manage_all: manageAll,
}: {
    articles: Paginator<Article>;
    manage_all: boolean;
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const can = useCan();
    const userId = usePage<SharedProps>().props.auth.user?.id;
    const canEdit = can('articles.update');
    const canDelete = can('articles.delete');

    const columns = useMemo(
        () => [
            column.accessor('id', { header: 'ID' }),
            column.accessor('title', { header: t('Title') }),
            column.accessor('slug', {
                header: t('Slug'),
                cell: (info) => <span className="font-mono text-xs">{info.getValue()}</span>,
            }),
            column.accessor((row) => row.user?.name ?? '-', { id: 'author', header: t('Author') }),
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
                                      href={`/articles/${row.original.id}`}
                                      name={row.original.title}
                                      canEdit={canEdit && mine}
                                      canDelete={canDelete && mine}
                                  />
                              );
                          },
                      }),
                  ]
                : []),
        ],
        [t, formatDateTime, canEdit, canDelete, manageAll, userId],
    );

    return (
        <Page
            title={t('Articles')}
            actions={
                can('articles.create') && (
                    <Button asChild>
                        <Link href="/articles/create">{t('New article')}</Link>
                    </Button>
                )
            }
        >
            <div className="space-y-4">
                <DataTable columns={columns} data={articles.data} />
                <Pagination paginator={articles} />
            </div>
        </Page>
    );
}
