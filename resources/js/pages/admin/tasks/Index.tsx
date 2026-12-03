import { Link } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { RecordActions } from '@/components/record-actions';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';
import type { Paginator } from '@/types';

type Task = {
    id: number;
    user_id: number;
    title: string;
    description?: string | null;
    status: string;
    due_at?: string | null;
    updated_at: string;
    user?: { id: number; name: string } | null;
};

const column = createColumnHelper<Task>();

export default function TasksIndex({ tasks }: { tasks: Paginator<Task> }) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const can = useCan();
    const canEdit = can('tasks.update');
    const canDelete = can('tasks.delete');

    const columns = useMemo(
        () => [
            column.accessor('id', { header: 'ID' }),
            column.accessor('title', { header: t('Title') }),
            column.accessor((row) => row.user?.name ?? '-', { id: 'owner', header: t('Owner') }),
            column.accessor('status', {
                header: t('Status'),
                cell: (info) => <Badge variant="secondary">{t(info.getValue())}</Badge>,
            }),
            column.accessor('due_at', {
                header: t('Due'),
                cell: (info) => formatDateTime(info.getValue()),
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
                          cell: ({ row }) => (
                              <RecordActions
                                  href={`/tasks/${row.original.id}`}
                                  name={row.original.title}
                                  canEdit={canEdit}
                                  canDelete={canDelete}
                              />
                          ),
                      }),
                  ]
                : []),
        ],
        [t, formatDateTime, canEdit, canDelete],
    );

    return (
        <Page
            title={t('Tasks')}
            actions={
                can('tasks.create') && (
                    <Button asChild>
                        <Link href="/tasks/create">{t('New task')}</Link>
                    </Button>
                )
            }
        >
            <div className="space-y-4">
                <DataTable columns={columns} data={tasks.data} />
                <Pagination paginator={tasks} />
            </div>
        </Page>
    );
}
