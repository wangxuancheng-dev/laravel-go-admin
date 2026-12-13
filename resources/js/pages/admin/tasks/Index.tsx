import { Link, router, usePage } from '@inertiajs/react';
import { createColumnHelper, type RowSelectionState } from '@tanstack/react-table';
import { useMemo, useState } from 'react';

import { BulkBar } from '@/components/bulk-bar';
import { useConfirm } from '@/components/confirm-dialog';
import { DataTable } from '@/components/data-table';
import { Combobox } from '@/components/combobox';
import { FilterField, ListFilters } from '@/components/list-filters';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { RecordActions } from '@/components/record-actions';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { listEmptyMessage, useListQuery } from '@/lib/list-query';
import { useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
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

export default function TasksIndex({
    tasks,
    q = '',
    status = '',
    manage_all: manageAll,
}: {
    tasks: Paginator<Task>;
    q?: string;
    status?: string;
    manage_all: boolean;
}) {
    const t = useT();
    const confirm = useConfirm();
    const { busy, confirmThen } = useVisitLock();
    const formatDateTime = useFormatDateTime();
    const can = useCan();
    const userId = usePage<SharedProps>().props.auth.user?.id;
    const canEdit = can('tasks.update');
    const canDelete = can('tasks.delete');
    const selectable = canEdit || canDelete;
    const [rowSelection, setRowSelection] = useState<RowSelectionState>({});
    const list = useListQuery('/tasks', { q, status }, { onVisit: () => setRowSelection({}) });

    const columns = useMemo(
        () => [
            column.accessor('id', { header: t('ID') }),
            column.accessor('title', {
                header: t('Title'),
                cell: ({ row }) => {
                    const mine = manageAll || row.original.user_id === userId;
                    return canEdit && mine ? (
                        <Link
                            href={`/tasks/${row.original.id}/edit`}
                            className="font-medium underline-offset-4 hover:underline"
                        >
                            {row.original.title}
                        </Link>
                    ) : (
                        <span className="font-medium">{row.original.title}</span>
                    );
                },
            }),
            column.accessor((row) => row.user?.name ?? '-', {
                id: 'owner',
                header: t('Owner'),
            }),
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
        () =>
            Object.keys(rowSelection)
                .filter((id) => rowSelection[id])
                .map(Number),
        [rowSelection],
    );

    async function bulkStatus(next: string) {
        if (!selectedIds.length) return;
        await confirmThen(
            () =>
                confirm({
                    title: t('Mark {count} selected tasks as {status}?', {
                        count: selectedIds.length,
                        status: t(next),
                    }),
                    confirmLabel: t('Confirm'),
                }),
            (opts) => router.post('/tasks/bulk-status', { ids: selectedIds, status: next }, opts),
            { onSuccess: () => setRowSelection({}) },
        );
    }

    async function bulkDestroy() {
        if (!selectedIds.length) return;
        await confirmThen(
            () =>
                confirm({
                    title: t('Delete {count} selected tasks?', {
                        count: selectedIds.length,
                    }),
                    description: t("This can't be undone."),
                    confirmLabel: t('Delete'),
                    destructive: true,
                }),
            (opts) => router.post('/tasks/bulk-destroy', { ids: selectedIds }, opts),
            { onSuccess: () => setRowSelection({}) },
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
            <div className="space-y-2">
                <ListFilters
                    list={list}
                    search="q"
                    searchPlaceholder={t('Name starts with…')}
                    fields={{
                        status: { label: t('Status'), display: (value) => t(value) },
                    }}
                >
                    <FilterField id="status" label={t('Status')}>
                        <Combobox
                            id="status"
                            className="h-8 min-h-8 w-full sm:w-40"
                            clearable
                            placeholder={t('All statuses')}
                            options={[
                                { value: 'open', label: t('open') },
                                { value: 'doing', label: t('doing') },
                                { value: 'done', label: t('done') },
                            ]}
                            value={list.values.status}
                            onChange={(status) => list.set({ status })}
                        />
                    </FilterField>
                </ListFilters>
                <DataTable
                    columns={columns}
                    data={tasks.data}
                    getRowId={(row) => String(row.id)}
                    columnSettingsKey="tasks"
                    onRefresh={list.refresh}
                    loading={list.pending}
                    empty={listEmptyMessage(t, list, { empty: t('No tasks.') })}
                    emptyAction={
                        list.active.length === 0 && can('tasks.create') ? (
                            <Button asChild size="sm">
                                <Link href="/tasks/create">{t('New task')}</Link>
                            </Button>
                        ) : undefined
                    }
                    enableRowSelection={selectable ? (row) => manageAll || row.original.user_id === userId : undefined}
                    rowSelection={selectable ? rowSelection : undefined}
                    onRowSelectionChange={selectable ? setRowSelection : undefined}
                    toolbarStart={
                        selectable ? (
                            <BulkBar inline count={selectedIds.length} onClear={() => setRowSelection({})}>
                                {canEdit && (
                                    <>
                                        <Button
                                            size="sm"
                                            variant="outline"
                                            disabled={busy}
                                            onClick={() => bulkStatus('open')}
                                        >
                                            {t('Mark open')}
                                        </Button>
                                        <Button
                                            size="sm"
                                            variant="outline"
                                            disabled={busy}
                                            onClick={() => bulkStatus('doing')}
                                        >
                                            {t('Mark doing')}
                                        </Button>
                                        <Button
                                            size="sm"
                                            variant="outline"
                                            disabled={busy}
                                            onClick={() => bulkStatus('done')}
                                        >
                                            {t('Mark done')}
                                        </Button>
                                    </>
                                )}
                                {canDelete && (
                                    <Button size="sm" variant="destructive" disabled={busy} onClick={bulkDestroy}>
                                        {t('Delete selected')}
                                    </Button>
                                )}
                            </BulkBar>
                        ) : undefined
                    }
                />
                <Pagination paginator={tasks} />
            </div>
        </Page>
    );
}
