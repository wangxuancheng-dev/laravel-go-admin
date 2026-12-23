import { Link } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { Combobox } from '@/components/combobox';
import { FilterField, ListFilters } from '@/components/list-filters';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { RunOutput } from '@/components/run-output';
import { Badge } from '@/components/ui/badge';
import { formatDuration, useFormatDateTime, useT } from '@/lib/i18n';
import { listEmptyMessage, useListQuery } from '@/lib/list-query';
import type { CursorPaginator, ScheduledTask, ScheduledTaskRun, ScheduledTaskTenantRun } from '@/types';

const runColumn = createColumnHelper<ScheduledTaskRun>();
const tenantColumn = createColumnHelper<ScheduledTaskTenantRun>();

export default function ScheduledTasksShow({
    task,
    runs,
    tenant_runs: tenantRuns,
    success = '',
    q = '',
    run_id: runID = '',
}: {
    task: Pick<ScheduledTask, 'name' | 'expression' | 'description' | 'scope'>;
    runs: CursorPaginator<ScheduledTaskRun>;
    tenant_runs: CursorPaginator<ScheduledTaskTenantRun>;
    success?: string;
    q?: string;
    run_id?: string;
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const list = useListQuery(`/platform/scheduled-tasks/${task.name}`, { success, q, run_id: runID });
    const isTenantTask = task.scope === 'tenants';

    const runColumns = useMemo(
        () => [
            runColumn.accessor('id', {
                header: t('Run'),
                cell: (info) => (
                    <Link
                        href={`/platform/scheduled-tasks/${task.name}?run_id=${info.getValue()}`}
                        className="font-mono text-xs underline-offset-4 hover:underline"
                    >
                        #{info.getValue()}
                    </Link>
                ),
            }),
            runColumn.accessor('finished_at', {
                header: t('Finished'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            runColumn.accessor('duration_ms', {
                header: t('Duration'),
                cell: (info) => formatDuration(info.getValue(), t),
            }),
            runColumn.accessor('success', {
                header: t('Result'),
                cell: (info) =>
                    info.getValue() ? (
                        <Badge variant="success">{t('Succeeded')}</Badge>
                    ) : (
                        <Badge className="border-transparent bg-red-100 text-red-800">{t('Failed')}</Badge>
                    ),
            }),
            runColumn.accessor('trigger', {
                header: t('Trigger'),
                cell: (info) => (info.getValue() === 'manual' ? t('Manual') : t('Scheduler')),
            }),
            runColumn.accessor('operator_name', {
                header: t('By'),
                cell: (info) => info.getValue() || t('System'),
            }),
            runColumn.accessor('output', {
                header: t('Output'),
                cell: (info) => <RunOutput value={info.getValue()} preview={320} />,
            }),
            runColumn.accessor('error', {
                header: t('Error'),
                cell: (info) => <span className="block max-w-md text-xs break-words">{info.getValue() || '-'}</span>,
            }),
        ],
        [t, formatDateTime, task.name],
    );

    const tenantColumns = useMemo(
        () => [
            tenantColumn.accessor('tenant_code', {
                header: t('Tenant'),
                cell: (info) => <span className="font-mono text-xs">{info.getValue()}</span>,
            }),
            tenantColumn.accessor('run_id', {
                header: t('Run'),
                cell: (info) => (info.getValue() ? `#${info.getValue()}` : '-'),
            }),
            tenantColumn.accessor('finished_at', {
                header: t('Finished'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            tenantColumn.accessor('duration_ms', {
                header: t('Duration'),
                cell: (info) => formatDuration(info.getValue(), t),
            }),
            tenantColumn.accessor('success', {
                header: t('Result'),
                cell: (info) =>
                    info.getValue() ? (
                        <Badge variant="success">{t('Succeeded')}</Badge>
                    ) : (
                        <Badge className="border-transparent bg-red-100 text-red-800">{t('Failed')}</Badge>
                    ),
            }),
            tenantColumn.accessor('output', {
                header: t('Output'),
                cell: (info) => <RunOutput value={info.getValue()} preview={240} />,
            }),
            tenantColumn.accessor('error', {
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
            <div className="space-y-8">
                <div className="space-y-1 text-sm text-zinc-500 dark:text-zinc-400">
                    <p>
                        {t(task.expression)}
                        {' · '}
                        {task.scope === 'tenants' ? t('Tenant tasks') : t('Platform tasks')}
                    </p>
                    {task.description ? <p>{t(task.description)}</p> : null}
                </div>

                <section className="space-y-2">
                    <h2 className="text-sm font-medium text-zinc-900 dark:text-zinc-50">{t('Runs')}</h2>
                    <ListFilters
                        list={list}
                        fields={{
                            success: {
                                label: t('Result'),
                                display: (value) =>
                                    value === '1' ? t('Succeeded') : value === '0' ? t('Failed') : value,
                            },
                            run_id: { label: t('Run') },
                        }}
                    >
                        <FilterField id="success" label={t('Result')}>
                            <Combobox
                                id="success"
                                className="h-8 min-h-8 w-full sm:w-40"
                                clearable
                                placeholder={t('All results')}
                                options={[
                                    { value: '1', label: t('Succeeded') },
                                    { value: '0', label: t('Failed') },
                                ]}
                                value={list.values.success}
                                onChange={(success) => list.set({ success })}
                            />
                        </FilterField>
                    </ListFilters>
                    <DataTable
                        columns={runColumns}
                        data={runs.data}
                        onRefresh={list.refresh}
                        loading={list.pending}
                        empty={listEmptyMessage(t, list, { empty: t('No runs yet.') })}
                    />
                    <Pagination paginator={runs} />
                </section>

                {isTenantTask ? (
                    <section className="space-y-2">
                        <h2 className="text-sm font-medium text-zinc-900 dark:text-zinc-50">{t('Tenant results')}</h2>
                        <ListFilters
                            list={list}
                            search="q"
                            searchPlaceholder={t('Tenant code starts with…')}
                            fields={{
                                q: { label: t('Tenant') },
                                success: {
                                    label: t('Result'),
                                    display: (value) =>
                                        value === '1' ? t('Succeeded') : value === '0' ? t('Failed') : value,
                                },
                                run_id: { label: t('Run') },
                            }}
                        >
                            <FilterField id="tenant-success" label={t('Result')}>
                                <Combobox
                                    id="tenant-success"
                                    className="h-8 min-h-8 w-full sm:w-40"
                                    clearable
                                    placeholder={t('All results')}
                                    options={[
                                        { value: '1', label: t('Succeeded') },
                                        { value: '0', label: t('Failed') },
                                    ]}
                                    value={list.values.success}
                                    onChange={(success) => list.set({ success })}
                                />
                            </FilterField>
                        </ListFilters>
                        <DataTable
                            columns={tenantColumns}
                            data={tenantRuns.data}
                            onRefresh={list.refresh}
                            loading={list.pending}
                            empty={listEmptyMessage(t, list, { empty: t('No tenant results yet.') })}
                        />
                        <Pagination paginator={tenantRuns} />
                    </section>
                ) : null}
            </div>
        </Page>
    );
}
