import { router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { SwitchField } from '@/components/form-fields';
import { Badge } from '@/components/ui/badge';
import { formatBytes, useFormatDateTime, useT } from '@/lib/i18n';
import { usePollWhile } from '@/lib/poll';
import { cn, useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

type ServerProcess = {
    id: number;
    host: string;
    role: 'web' | 'worker' | 'scheduler';
    queues: string;
    version: string;
    started_at: string;
    seen_at: string;
    cpu_percent: number;
    memory_used: number;
    memory_total: number;
    disk_used: number;
    disk_total: number;
    db_in_use: number;
    db_max: number;
    online: boolean;
};

type QueueState = { name: string; pending: number; delayed: number; reserved: number; worked: boolean };

export type ServerStatus = {
    enabled: boolean;
    processes: ServerProcess[];
    alerts: { id: number; problem: string; started_at: string }[];
    queues: QueueState[] | null;
    failed_jobs: number;
};

const roleLabels = { web: 'Web server', worker: 'Queue worker', scheduler: 'Scheduler' };
const red = 'border-transparent bg-red-100 text-red-800';

const processColumn = createColumnHelper<ServerProcess>();
const queueColumn = createColumnHelper<QueueState>();

export function ServersTab({ servers }: { servers: ServerStatus }) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const can = useCan();
    const { busy, run } = useVisitLock();
    usePollWhile(servers.enabled, ['servers'], 15000);

    const processColumns = useMemo(
        () => [
            processColumn.accessor('host', {
                header: t('Server'),
                // Named once per server, above its other processes.
                cell: ({ row, table }) => {
                    const rows = table.getRowModel().rows;
                    const above = rows[rows.findIndex((other) => other.id === row.id) - 1];
                    return above?.original.host === row.original.host ? null : (
                        <span className="font-medium">{row.original.host}</span>
                    );
                },
                enableSorting: false,
            }),
            processColumn.accessor('role', {
                header: t('Role'),
                cell: ({ row }) => (
                    <div>
                        {t(roleLabels[row.original.role])}
                        {row.original.queues ? (
                            <div className="font-mono text-xs text-zinc-500">
                                {row.original.queues.split(',').join(', ')}
                            </div>
                        ) : null}
                    </div>
                ),
                enableSorting: false,
            }),
            processColumn.accessor('online', {
                header: t('Status'),
                cell: ({ getValue }) =>
                    getValue() ? (
                        <Badge variant="success">{t('Online')}</Badge>
                    ) : (
                        <Badge className={red}>{t('Offline')}</Badge>
                    ),
                enableSorting: false,
            }),
            processColumn.accessor('cpu_percent', {
                header: t('CPU'),
                cell: ({ row, getValue }) => (row.original.online ? `${getValue()}%` : '-'),
                enableSorting: false,
            }),
            processColumn.display({
                id: 'memory',
                header: t('Memory'),
                cell: ({ row: { original: p } }) => (
                    <Used online={p.online} used={p.memory_used} total={p.memory_total} limit={90} />
                ),
            }),
            processColumn.display({
                id: 'disk',
                header: t('Disk'),
                cell: ({ row: { original: p } }) => (
                    <Used online={p.online} used={p.disk_used} total={p.disk_total} limit={90} />
                ),
            }),
            processColumn.display({
                id: 'db',
                header: t('Database connections'),
                cell: ({ row: { original: p } }) =>
                    p.online ? `${p.db_in_use} / ${p.db_max > 0 ? p.db_max : t('Unlimited')}` : '-',
            }),
            processColumn.accessor('version', {
                header: t('Version'),
                cell: (info) => <span className="font-mono text-xs">{info.getValue() || '-'}</span>,
                enableSorting: false,
            }),
            processColumn.accessor('seen_at', {
                header: t('Last report'),
                cell: (info) => formatDateTime(info.getValue()),
                enableSorting: false,
            }),
        ],
        [t, formatDateTime],
    );

    const queueColumns = useMemo(
        () => [
            queueColumn.accessor('name', {
                header: t('Queue'),
                cell: (info) => <span className="font-mono text-xs">{info.getValue()}</span>,
            }),
            queueColumn.accessor('worked', {
                header: t('Worker'),
                cell: ({ getValue }) =>
                    getValue() ? (
                        <Badge variant="success">{t('Online')}</Badge>
                    ) : (
                        <Badge className={red}>{t('None')}</Badge>
                    ),
            }),
            queueColumn.accessor('pending', { header: t('Jobs waiting') }),
            queueColumn.accessor('reserved', { header: t('Running') }),
            queueColumn.accessor('delayed', { header: t('Delayed') }),
        ],
        [t],
    );

    return (
        <div className="space-y-4">
            <SwitchField
                id="server-monitor"
                label={t('Server monitor')}
                description={t(
                    'Every server reports its state, and operators are notified when one stops, a queue has no worker, or memory or a disk fills up. Applies to all servers within a minute.',
                )}
                checked={servers.enabled}
                disabled={busy || !can('platform.tenants.manage')}
                onCheckedChange={(enabled) => run((opts) => router.put('/platform/ops/servers', { enabled }, opts))}
            />
            {servers.enabled ? (
                <>
                    {servers.alerts.length > 0 ? (
                        <ul
                            role="status"
                            className="space-y-1 rounded-lg border border-red-200 bg-red-50 p-4 text-sm text-red-800 dark:border-red-900 dark:bg-red-950 dark:text-red-200"
                        >
                            {servers.alerts.map((alert) => (
                                <li key={alert.id}>
                                    {alert.problem}{' '}
                                    <span className="text-xs opacity-80">
                                        {t('since {time}', { time: formatDateTime(alert.started_at) })}
                                    </span>
                                </li>
                            ))}
                        </ul>
                    ) : null}
                    <DataTable
                        columns={processColumns}
                        data={servers.processes}
                        getRowId={(p) => String(p.id)}
                        empty={t('No server has reported yet.')}
                    />
                    {servers.queues === null || servers.queues.length > 0 ? (
                        <DataTable
                            columns={queueColumns}
                            data={servers.queues ?? []}
                            getRowId={(q) => q.name}
                            empty={t("The queue can't be reached.")}
                        />
                    ) : null}
                    <p className="text-sm text-zinc-600 dark:text-zinc-300">
                        {t('Failed jobs, all workspaces: {count}', { count: servers.failed_jobs })}
                    </p>
                </>
            ) : null}
        </div>
    );
}

function Used({ online, used, total, limit }: { online: boolean; used: number; total: number; limit?: number }) {
    if (!online || total <= 0) return '-';
    const percent = Math.floor((used / total) * 100);
    return (
        <div className={cn(limit && percent >= limit && 'text-red-600 dark:text-red-400')}>
            {percent}%
            <div className="text-xs text-zinc-500">
                {formatBytes(used)} / {formatBytes(total)}
            </div>
        </div>
    );
}
