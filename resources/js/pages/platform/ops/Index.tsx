import { Link, router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useState } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { DataTable } from '@/components/data-table';
import { filterSelectClass } from '@/components/list-filters';
import { Page } from '@/components/page';
import { RunOutput } from '@/components/run-output';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

type OpsAction = {
    id: string;
    title: string;
    description: string;
    has_store?: boolean;
};

type OpsRun = {
    id: number;
    action: string;
    store?: string;
    success: boolean;
    output?: string;
    error?: string;
    operator_name?: string;
    created_at: string;
};

type MigrationRow = {
    name: string;
    batch: number;
    pending: boolean;
};

const actionTitles: Record<string, string> = {
    cache_clear: 'Clear cache',
    queue_restart: 'Restart queues',
};

const runColumn = createColumnHelper<OpsRun>();
const migrationColumn = createColumnHelper<MigrationRow>();

export default function PlatformOpsIndex({
    actions,
    cache_store: cacheStore,
    runs = [],
    migrations,
}: {
    actions: OpsAction[];
    cache_store: string;
    runs?: OpsRun[];
    migrations: MigrationRow[];
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const can = useCan();
    const manage = can('platform.tenants.manage');
    const canViewSecurityLogs = can('security.view');
    const confirm = useConfirm();
    const { busy, confirmThen } = useVisitLock();
    const [store, setStore] = useState('');
    const [pendingOnly, setPendingOnly] = useState(false);

    const pendingCount = useMemo(() => migrations.filter((row) => row.pending).length, [migrations]);
    const visibleMigrations = useMemo(
        () => (pendingOnly ? migrations.filter((row) => row.pending) : migrations),
        [migrations, pendingOnly],
    );

    const runColumns = useMemo(
        () => [
            runColumn.accessor('created_at', {
                header: t('Time'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            runColumn.accessor('action', {
                header: t('Action'),
                cell: ({ row }) => {
                    const label = actionTitles[row.original.action]
                        ? t(actionTitles[row.original.action])
                        : row.original.action;
                    return (
                        <div className="flex flex-wrap items-center gap-2">
                            <span className="font-medium">{label}</span>
                            {row.original.store ? (
                                <Badge variant="secondary" className="font-mono text-[11px]">
                                    {row.original.store}
                                </Badge>
                            ) : null}
                        </div>
                    );
                },
            }),
            runColumn.accessor('operator_name', {
                header: t('Operator'),
                cell: (info) => info.getValue() || '-',
            }),
            runColumn.display({
                id: 'result',
                header: t('Result'),
                cell: ({ row }) => (
                    <div className="space-y-1">
                        {row.original.success ? (
                            <Badge variant="success">{t('Succeeded')}</Badge>
                        ) : (
                            <Badge className="border-transparent bg-red-100 text-red-800">{t('Failed')}</Badge>
                        )}
                        {row.original.output ? <RunOutput value={row.original.output} preview={160} /> : null}
                        {row.original.error ? (
                            <RunOutput
                                value={row.original.error}
                                preview={160}
                                className="[&_pre]:text-red-600 dark:[&_pre]:text-red-400"
                            />
                        ) : null}
                    </div>
                ),
            }),
        ],
        [t, formatDateTime],
    );

    const migrationColumns = useMemo(
        () => [
            migrationColumn.accessor('name', {
                header: t('Migration'),
                cell: (info) => <span className="font-mono text-xs">{info.getValue()}</span>,
            }),
            migrationColumn.accessor('batch', {
                header: t('Batch'),
                cell: (info) => (info.row.original.pending ? '-' : info.getValue()),
            }),
            migrationColumn.accessor('pending', {
                header: t('Status'),
                cell: ({ getValue }) =>
                    getValue() ? (
                        <Badge className="border-transparent bg-amber-100 text-amber-900">{t('Pending')}</Badge>
                    ) : (
                        <Badge variant="success">{t('Ran')}</Badge>
                    ),
            }),
        ],
        [t],
    );

    async function run(action: OpsAction) {
        const body = action.has_store ? { store } : {};
        await confirmThen(
            () =>
                confirm({
                    title: t('Run {action}?', { action: t(action.title) }),
                    description: t(action.description),
                    confirmLabel: t('Run'),
                }),
            (opts) => router.post(`/platform/ops/${action.id}`, body, opts),
        );
    }

    return (
        <Page title={t('Maintenance')}>
            <Tabs defaultValue="actions">
                <TabsList>
                    <TabsTrigger value="actions">{t('Safe actions')}</TabsTrigger>
                    <TabsTrigger value="runs" className="gap-1.5">
                        {t('Recent runs')}
                        {runs.length > 0 ? (
                            <Badge variant="secondary" className="px-1.5 py-0 text-[11px]">
                                {runs.length}
                            </Badge>
                        ) : null}
                    </TabsTrigger>
                    <TabsTrigger value="migrations" className="gap-1.5">
                        {t('Migration status')}
                        {pendingCount > 0 ? (
                            <Badge className="border-transparent bg-amber-100 px-1.5 py-0 text-[11px] text-amber-900">
                                {pendingCount}
                            </Badge>
                        ) : null}
                    </TabsTrigger>
                </TabsList>

                <TabsContent value="actions">
                    <div className="divide-y rounded-lg border border-zinc-200 dark:border-zinc-800">
                        {actions.map((action) => (
                            <div
                                key={action.id}
                                className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between"
                            >
                                <div className="space-y-1">
                                    <div className="flex flex-wrap items-center gap-2">
                                        <span className="font-medium">{t(action.title)}</span>
                                        {action.has_store ? (
                                            <Badge variant="secondary" className="font-mono text-[11px]">
                                                {t('Current: {store}', { store: cacheStore })}
                                            </Badge>
                                        ) : null}
                                    </div>
                                    <p className="max-w-xl text-sm text-zinc-600 dark:text-zinc-300">
                                        {t(action.description)}
                                    </p>
                                    {action.has_store && manage ? (
                                        <label className="mt-2 flex flex-wrap items-center gap-2 text-sm">
                                            <span className="text-zinc-500">{t('Cache store')}</span>
                                            <select
                                                className={filterSelectClass + ' sm:w-40'}
                                                value={store}
                                                onChange={(e) => setStore(e.target.value)}
                                            >
                                                <option value="">
                                                    {t('Default ({store})', { store: cacheStore })}
                                                </option>
                                                <option value="database">database</option>
                                                <option value="redis">redis</option>
                                                <option value="memory">memory</option>
                                            </select>
                                        </label>
                                    ) : null}
                                </div>
                                {manage ? (
                                    <Button type="button" variant="outline" disabled={busy} onClick={() => run(action)}>
                                        {t('Run')}
                                    </Button>
                                ) : null}
                            </div>
                        ))}
                    </div>
                </TabsContent>

                <TabsContent value="runs" className="space-y-4">
                    {canViewSecurityLogs ? (
                        <div className="flex justify-end">
                            <Link
                                href="/platform/security-logs?event=platform.ops.run"
                                className="text-xs text-zinc-500 underline-offset-4 hover:text-zinc-900 hover:underline dark:text-zinc-400 dark:hover:text-zinc-100"
                            >
                                {t('View security logs')}
                            </Link>
                        </div>
                    ) : null}
                    <DataTable columns={runColumns} data={runs} empty={t('No runs yet.')} />
                </TabsContent>

                <TabsContent value="migrations" className="space-y-4">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                        <span className="text-xs text-zinc-500 dark:text-zinc-400">
                            {pendingCount > 0
                                ? t('{count} pending', { count: pendingCount })
                                : t('All migrations have run')}
                        </span>
                        <label className="flex items-center gap-2 text-xs text-zinc-600 dark:text-zinc-300">
                            <input
                                type="checkbox"
                                className="h-3.5 w-3.5 rounded border-zinc-300 dark:border-zinc-700"
                                checked={pendingOnly}
                                onChange={(e) => setPendingOnly(e.target.checked)}
                            />
                            {t('Pending only')}
                        </label>
                    </div>
                    <DataTable
                        columns={migrationColumns}
                        data={visibleMigrations}
                        empty={t('No migrations registered.')}
                    />
                </TabsContent>
            </Tabs>
        </Page>
    );
}
