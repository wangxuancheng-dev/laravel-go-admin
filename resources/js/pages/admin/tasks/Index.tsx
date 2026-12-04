import { Link, router, usePage } from '@inertiajs/react';
import { createColumnHelper, type OnChangeFn, type RowSelectionState, type SortingState } from '@tanstack/react-table';
import { useMemo, useState } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { DataTable } from '@/components/data-table';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { RecordActions } from '@/components/record-actions';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';
import type { Paginator, SharedProps } from '@/types';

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

const SORTABLE = new Set(['id', 'title', 'status', 'due_at', 'updated_at']);

export default function TasksIndex({
    tasks,
    sort = 'id',
    dir = 'desc',
    manage_all: manageAll,
}: {
    tasks: Paginator<Task>;
    sort?: string;
    dir?: string;
    manage_all: boolean;
}) {
    const t = useT();
    const confirm = useConfirm();
    const formatDateTime = useFormatDateTime();
    const can = useCan();
    const userId = usePage<SharedProps>().props.auth.user?.id;
    const canEdit = can('tasks.update');
    const canDelete = can('tasks.delete');
    const selectable = canEdit || canDelete;

    const [rowSelection, setRowSelection] = useState<RowSelectionState>({});

    const sorting = useMemo<SortingState>(
        () => [{ id: SORTABLE.has(sort) ? sort : 'id', desc: dir !== 'asc' }],
        [sort, dir],
    );

    const columns = useMemo(
        () => [
            column.accessor('id', { header: 'ID', enableSorting: true }),
            column.accessor('title', { header: t('Title'), enableSorting: true }),
            column.accessor((row) => row.user?.name ?? '-', {
                id: 'owner',
                header: t('Owner'),
                enableSorting: false,
            }),
            column.accessor('status', {
                header: t('Status'),
                enableSorting: true,
                cell: (info) => <Badge variant="secondary">{t(info.getValue())}</Badge>,
            }),
            column.accessor('due_at', {
                header: t('Due'),
                enableSorting: true,
                cell: (info) => formatDateTime(info.getValue()),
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
                                      href={`/tasks/${row.original.id}`}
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

    const selectedIds = useMemo(
        () => Object.keys(rowSelection).filter((id) => rowSelection[id]).map(Number),
        [rowSelection],
    );

    const onSortingChange: OnChangeFn<SortingState> = (updater) => {
        const next = typeof updater === 'function' ? updater(sorting) : updater;
        const first = next[0];
        const params = new URLSearchParams();
        if (first && SORTABLE.has(first.id)) {
            params.set('sort', first.id);
            params.set('dir', first.desc ? 'desc' : 'asc');
        }
        const query = params.toString();
        router.get(query ? `/tasks?${query}` : '/tasks', {}, { preserveState: true, preserveScroll: true });
        setRowSelection({});
    };

    async function bulkStatus(status: string) {
        if (!selectedIds.length) return;
        router.post(
            '/tasks/bulk-status',
            { ids: selectedIds, status },
            {
                preserveScroll: true,
                onSuccess: () => setRowSelection({}),
            },
        );
    }

    async function bulkDestroy() {
        if (!selectedIds.length) return;
        const ok = await confirm({
            title: t('Delete {count} selected tasks?', { count: selectedIds.length }),
            description: t("This can't be undone."),
            confirmLabel: t('Delete'),
            destructive: true,
        });
        if (!ok) return;
        router.post(
            '/tasks/bulk-destroy',
            { ids: selectedIds },
            {
                preserveScroll: true,
                onSuccess: () => setRowSelection({}),
            },
        );
    }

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
                {selectable && selectedIds.length > 0 && (
                    <div className="flex flex-wrap items-center gap-2 rounded-xl border border-zinc-200 bg-zinc-50 px-3 py-2">
                        <span className="text-sm text-zinc-600">
                            {t('{count} selected', { count: selectedIds.length })}
                        </span>
                        {canEdit && (
                            <>
                                <Button size="sm" variant="outline" onClick={() => bulkStatus('open')}>
                                    {t('Mark open')}
                                </Button>
                                <Button size="sm" variant="outline" onClick={() => bulkStatus('doing')}>
                                    {t('Mark doing')}
                                </Button>
                                <Button size="sm" variant="outline" onClick={() => bulkStatus('done')}>
                                    {t('Mark done')}
                                </Button>
                            </>
                        )}
                        {canDelete && (
                            <Button size="sm" variant="destructive" onClick={bulkDestroy}>
                                {t('Delete selected')}
                            </Button>
                        )}
                    </div>
                )}
                <DataTable
                    columns={columns}
                    data={tasks.data}
                    getRowId={(row) => String(row.id)}
                    enableRowSelection={
                        selectable
                            ? (row) => manageAll || row.original.user_id === userId
                            : undefined
                    }
                    rowSelection={selectable ? rowSelection : undefined}
                    onRowSelectionChange={selectable ? setRowSelection : undefined}
                    sorting={sorting}
                    onSortingChange={onSortingChange}
                />
                <Pagination paginator={tasks} />
            </div>
        </Page>
    );
}
