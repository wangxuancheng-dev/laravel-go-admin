import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { FilterField, filterSelectClass, ListFilters } from '@/components/list-filters';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { RunOutput } from '@/components/run-output';
import { Badge } from '@/components/ui/badge';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { listEmptyMessage, useListQuery } from '@/lib/list-query';
import type { CursorPaginator, ScheduledTask, ScheduledTaskRun } from '@/types';

const column = createColumnHelper<ScheduledTaskRun>();

export default function ScheduledTasksShow({
    task,
    runs,
    success = '',
}: {
    task: Pick<ScheduledTask, 'name' | 'expression' | 'description'>;
    runs: CursorPaginator<ScheduledTaskRun>;
    success?: string;
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const list = useListQuery(`/platform/scheduled-tasks/${task.name}`, { success });

    const columns = useMemo(
        () => [
            column.accessor('finished_at', {
                header: t('Finished'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            column.accessor('duration_ms', {
                header: t('Duration'),
                cell: (info) => `${info.getValue()} ms`,
            }),
            column.accessor('success', {
                header: t('Result'),
                cell: (info) =>
                    info.getValue() ? (
                        <Badge variant="success">{t('Succeeded')}</Badge>
                    ) : (
                        <Badge className="border-transparent bg-red-100 text-red-800">{t('Failed')}</Badge>
                    ),
            }),
            column.accessor('trigger', {
                header: t('Trigger'),
                cell: (info) => (info.getValue() === 'manual' ? t('Manual') : t('Scheduler')),
            }),
            column.accessor('operator_name', {
                header: t('By'),
                cell: (info) => info.getValue() || t('System'),
            }),
            column.accessor('output', {
                header: t('Output'),
                cell: (info) => <RunOutput value={info.getValue()} preview={320} />,
            }),
            column.accessor('error', {
                header: t('Error'),
                cell: (info) => <span className="block max-w-md text-xs break-words">{info.getValue() || '-'}</span>,
            }),
        ],
        [t, formatDateTime],
    );

    return (
        <Page
            title={task.name}
            breadcrumbs={[{ label: t('Scheduled tasks'), href: '/platform/scheduled-tasks' }, { label: task.name }]}
        >
            <div className="space-y-4">
                <div className="space-y-1 text-sm text-zinc-500 dark:text-zinc-400">
                    <p>{t(task.expression)}</p>
                    {task.description ? <p>{t(task.description)}</p> : null}
                </div>
                <ListFilters
                    list={list}
                    fields={{
                        success: {
                            label: t('Result'),
                            display: (value) => (value === '1' ? t('Succeeded') : value === '0' ? t('Failed') : value),
                        },
                    }}
                >
                    <FilterField id="success" label={t('Result')}>
                        <select
                            id="success"
                            className={filterSelectClass}
                            value={list.values.success}
                            onChange={(e) => list.set({ success: e.target.value })}
                        >
                            <option value="">{t('All results')}</option>
                            <option value="1">{t('Succeeded')}</option>
                            <option value="0">{t('Failed')}</option>
                        </select>
                    </FilterField>
                </ListFilters>
                <DataTable
                    columns={columns}
                    data={runs.data}
                    empty={listEmptyMessage(t, list, { empty: t('No runs yet.') })}
                />
                <Pagination paginator={runs} />
            </div>
        </Page>
    );
}
