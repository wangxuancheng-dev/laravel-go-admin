import { Link, router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { Play } from 'lucide-react';
import { useMemo } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { DataTable } from '@/components/data-table';
import { Page } from '@/components/page';
import { RunOutput } from '@/components/run-output';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import type { ScheduledTask } from '@/types';

const column = createColumnHelper<ScheduledTask>();

function RunTaskButton({ task }: { task: ScheduledTask }) {
    const t = useT();
    const confirm = useConfirm();
    const { busy, confirmThen } = useVisitLock();

    async function run() {
        await confirmThen(
            () =>
                confirm({
                    title: t('Run {task} now?', { task: task.name }),
                    description: t('The task runs now, outside its schedule, and the page waits until it finishes.'),
                    confirmLabel: t('Run now'),
                }),
            (opts) => router.post(`/platform/scheduled-tasks/${task.name}/run`, {}, opts),
        );
    }

    return (
        <Button size="sm" variant="outline" disabled={busy} onClick={run}>
            <Play className="h-3.5 w-3.5" />
            {t('Run now')}
        </Button>
    );
}

function TaskTable({ tasks, manage }: { tasks: ScheduledTask[]; manage: boolean }) {
    const t = useT();
    const formatDateTime = useFormatDateTime();

    const columns = useMemo(
        () => [
            column.accessor('name', {
                header: t('Task'),
                cell: (info) => (
                    <Link
                        href={`/platform/scheduled-tasks/${info.getValue()}`}
                        className="font-mono text-xs underline-offset-4 hover:underline"
                    >
                        {info.getValue()}
                    </Link>
                ),
            }),
            column.accessor('description', {
                header: t('Description'),
                cell: (info) => (
                    <span className="block max-w-md text-sm text-zinc-600 dark:text-zinc-300">
                        {t(info.getValue())}
                    </span>
                ),
            }),
            column.accessor('expression', {
                header: t('Schedule'),
                cell: (info) => t(info.getValue()),
            }),
            column.accessor('last_run', {
                id: 'last_run_at',
                header: t('Last run'),
                cell: (info) => {
                    const run = info.getValue();
                    return run ? formatDateTime(run.finished_at) : t('Never run');
                },
            }),
            column.display({
                id: 'duration',
                header: t('Duration'),
                cell: ({ row }) => {
                    const run = row.original.last_run;
                    return run ? `${run.duration_ms} ms` : '-';
                },
            }),
            column.display({
                id: 'result',
                header: t('Result'),
                cell: ({ row }) => {
                    const run = row.original.last_run;
                    if (!run) return '-';
                    return (
                        <div className="space-y-1">
                            <div className="flex items-center gap-2">
                                {run.success ? (
                                    <Badge variant="success">{t('Succeeded')}</Badge>
                                ) : (
                                    <Badge className="border-transparent bg-red-100 text-red-800">{t('Failed')}</Badge>
                                )}
                                <span className="text-xs text-zinc-500 dark:text-zinc-400">
                                    {run.trigger === 'manual' ? t('Manual') : t('Scheduler')}
                                </span>
                            </div>
                            {run.output ? <RunOutput value={run.output} preview={160} /> : null}
                            {run.error && <span className="block max-w-md text-xs break-words">{run.error}</span>}
                        </div>
                    );
                },
            }),
            ...(manage
                ? [
                      column.display({
                          id: 'actions',
                          header: t('Actions'),
                          cell: ({ row }) => <RunTaskButton task={row.original} />,
                      }),
                  ]
                : []),
        ],
        [t, formatDateTime, manage],
    );

    return <DataTable columns={columns} data={tasks} empty={t('No scheduled tasks.')} />;
}

export default function ScheduledTasksIndex({ tasks }: { tasks: ScheduledTask[] }) {
    const t = useT();
    const manage = useCan()('platform.tenants.manage');
    const platformTasks = useMemo(() => tasks.filter((task) => task.scope === 'platform'), [tasks]);
    const tenantTasks = useMemo(() => tasks.filter((task) => task.scope === 'tenants'), [tasks]);

    return (
        <Page title={t('Scheduled tasks')}>
            <div className="space-y-8">
                <section className="space-y-4">
                    <h2 className="text-sm font-medium text-zinc-900 dark:text-zinc-50">{t('Platform tasks')}</h2>
                    <TaskTable tasks={platformTasks} manage={manage} />
                </section>
                <section className="space-y-4">
                    <h2 className="text-sm font-medium text-zinc-900 dark:text-zinc-50">{t('Tenant tasks')}</h2>
                    <TaskTable tasks={tenantTasks} manage={manage} />
                </section>
            </div>
        </Page>
    );
}
