import { Link } from '@inertiajs/react';

import { StatCard } from '@/components/stat-card';
import { Page } from '@/components/page';
import { TrendCard, type DayPoint } from '@/components/trend-chart';
import { OperationStatusBadge, operationKindLabels, RetryOperationButton } from '@/components/tenant-operation';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { planName, useCan } from '@/lib/utils';
import type { Plan, TenantOperation } from '@/types';

export default function PlatformDashboard({
    stats,
    active_ops: activeOps = [],
    failed_ops: failedOps = [],
    top_usage: topUsage = [],
    usage_days: usageDays = 7,
    plans = [],
    trends,
}: {
    stats: {
        tenants: number;
        ready: number;
        pending: number;
        suspended: number;
        ending: number;
        needs_migration: number;
        online?: number;
    };
    active_ops?: TenantOperation[];
    failed_ops?: TenantOperation[];
    top_usage?: TenantCalls[];
    usage_days?: number;
    plans?: Plan[];
    /** Deferred: undefined until the follow-up request returns. */
    trends?: { tenants: DayPoint[]; api: DayPoint[] };
}) {
    const t = useT();

    return (
        <Page title={t('Platform dashboard')}>
            <div className="space-y-6">
                <div className="grid gap-4 md:grid-cols-3 xl:grid-cols-6">
                    <StatCard title={t('Tenants')} value={stats.tenants} href="/platform/tenants" />
                    <StatCard title={t('Ready')} value={stats.ready} href="/platform/tenants?status=ready" />
                    <StatCard title={t('Pending')} value={stats.pending} href="/platform/tenants?status=pending" />
                    <StatCard
                        title={t('Suspended')}
                        value={stats.suspended}
                        href="/platform/tenants?status=suspended"
                    />
                    <StatCard
                        title={t('Needs migration')}
                        value={stats.needs_migration}
                        href="/platform/tenants?migration=pending"
                    />
                    <StatCard
                        title={t('Plans ending in 7 days')}
                        value={stats.ending}
                        href="/platform/tenants?ending=7"
                    />
                    {stats.online !== undefined && (
                        <StatCard title={t('Online now')} value={stats.online} href="/platform/users?online=1" />
                    )}
                </div>

                <div className="grid gap-4 lg:grid-cols-2">
                    <TrendCard title={t('New tenants')} points={trends?.tenants} kind="bar" />
                    <TrendCard title={t('API requests, all tenants')} points={trends?.api} kind="area" />
                </div>

                <TopUsage rows={topUsage} days={usageDays} plans={plans} />

                <OpsSection
                    title={t('Active operations')}
                    empty={t('No queued or running operations.')}
                    rows={activeOps}
                    viewAll="/platform/operations"
                />
                <OpsSection
                    title={t('Recent failures')}
                    empty={t('No recent failed operations.')}
                    rows={failedOps}
                    viewAll="/platform/operations?status=failed"
                />
            </div>
        </Page>
    );
}

type TenantCalls = {
    tenant_id: number;
    code: string;
    name: string;
    plan: string;
    calls: number;
};

/** The tenants making the most API calls, to watch quotas and abuse. */
function TopUsage({ rows, days, plans }: { rows: TenantCalls[]; days: number; plans: Plan[] }) {
    const t = useT();
    const max = rows[0]?.calls ?? 0;

    return (
        <section className="space-y-3">
            <div>
                <h2 className="text-sm font-semibold text-zinc-800 dark:text-zinc-200">
                    {t('Top API usage, last {days} days', { days })}
                </h2>
            </div>
            {rows.length === 0 ? (
                <p className="text-sm text-zinc-500 dark:text-zinc-400">{t('No API usage recorded yet.')}</p>
            ) : (
                <div className="overflow-x-auto rounded-xl border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900">
                    <table className="w-full text-sm">
                        <thead className="bg-zinc-50 dark:bg-zinc-900 text-left text-zinc-500 dark:text-zinc-400">
                            <tr>
                                <th className="w-10 px-3 py-2">#</th>
                                <th className="px-3 py-2">{t('Tenant')}</th>
                                <th className="px-3 py-2">{t('Plan')}</th>
                                <th className="px-3 py-2">{t('API calls')}</th>
                            </tr>
                        </thead>
                        <tbody>
                            {rows.map((row, index) => (
                                <tr key={row.tenant_id} className="border-t border-zinc-100 dark:border-zinc-800">
                                    <td className="px-3 py-2 text-zinc-500 dark:text-zinc-400">{index + 1}</td>
                                    <td className="px-3 py-2">
                                        <Link
                                            className="font-medium underline-offset-4 hover:underline"
                                            href={`/platform/tenants/${row.tenant_id}`}
                                        >
                                            {row.name || row.code}
                                        </Link>
                                        <span className="ml-2 font-mono text-xs text-zinc-500 dark:text-zinc-400">
                                            {row.code}
                                        </span>
                                    </td>
                                    <td className="px-3 py-2">{t(planName(plans, row.plan))}</td>
                                    <td className="px-3 py-2">
                                        <div className="flex items-center gap-2">
                                            <div className="h-1.5 w-24 overflow-hidden rounded-full bg-zinc-100 dark:bg-zinc-800">
                                                <div
                                                    className="h-full rounded-full bg-zinc-700"
                                                    style={{
                                                        width: `${max > 0 ? (row.calls / max) * 100 : 0}%`,
                                                    }}
                                                />
                                            </div>
                                            <span className="tabular-nums">{row.calls.toLocaleString()}</span>
                                        </div>
                                    </td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                </div>
            )}
        </section>
    );
}

function OpsSection({
    title,
    empty,
    rows,
    viewAll,
}: {
    title: string;
    empty: string;
    rows: TenantOperation[];
    viewAll: string;
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const manage = useCan()('platform.tenants.manage');

    return (
        <section className="space-y-3">
            <div className="flex items-center justify-between gap-2">
                <h2 className="text-sm font-semibold text-zinc-800 dark:text-zinc-200">{title}</h2>
                <Link
                    href={viewAll}
                    className="text-sm text-zinc-500 underline-offset-4 hover:text-zinc-800 hover:underline dark:text-zinc-400 dark:hover:text-zinc-200"
                >
                    {t('View all')}
                </Link>
            </div>
            {rows.length === 0 ? (
                <p className="text-sm text-zinc-500 dark:text-zinc-400">{empty}</p>
            ) : (
                <div className="overflow-x-auto rounded-xl border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900">
                    <table className="w-full text-sm">
                        <thead className="bg-zinc-50 dark:bg-zinc-900 text-left text-zinc-500 dark:text-zinc-400">
                            <tr>
                                <th className="px-3 py-2">{t('Tenant')}</th>
                                <th className="px-3 py-2">{t('Kind')}</th>
                                <th className="px-3 py-2">{t('Status')}</th>
                                <th className="px-3 py-2">{t('Message')}</th>
                                <th className="px-3 py-2">{t('Created')}</th>
                                {manage && <th className="px-3 py-2" />}
                            </tr>
                        </thead>
                        <tbody>
                            {rows.map((row) => (
                                <tr key={row.id} className="border-t border-zinc-100 dark:border-zinc-800">
                                    <td className="px-3 py-2">
                                        <Link
                                            className="font-mono text-xs underline-offset-4 hover:underline"
                                            href={`/platform/tenants/${row.tenant_id}`}
                                        >
                                            {row.tenant_code}
                                        </Link>
                                    </td>
                                    <td className="px-3 py-2">{t(operationKindLabels[row.kind] ?? row.kind)}</td>
                                    <td className="px-3 py-2">
                                        <OperationStatusBadge status={row.status} />
                                    </td>
                                    <td
                                        className="max-w-xs truncate px-3 py-2 text-zinc-600 dark:text-zinc-400"
                                        title={row.message ?? undefined}
                                    >
                                        {row.message || '—'}
                                    </td>
                                    <td className="px-3 py-2">{formatDateTime(row.created_at)}</td>
                                    {manage && (
                                        <td className="px-3 py-2 text-right">
                                            <RetryOperationButton operation={row} />
                                        </td>
                                    )}
                                </tr>
                            ))}
                        </tbody>
                    </table>
                </div>
            )}
        </section>
    );
}
