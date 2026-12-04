import { Link } from '@inertiajs/react';

import { StatCard } from '@/components/stat-card';
import { Page } from '@/components/page';
import { OperationStatusBadge, operationKindLabels, RetryOperationButton } from '@/components/tenant-operation';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';
import type { TenantOperation } from '@/types';

export default function PlatformDashboard({
    stats,
    active_ops: activeOps = [],
    failed_ops: failedOps = [],
}: {
    stats: { tenants: number; ready: number; pending: number; suspended: number };
    active_ops?: TenantOperation[];
    failed_ops?: TenantOperation[];
}) {
    const t = useT();

    return (
        <Page title={t('Platform dashboard')}>
            <div className="space-y-6">
                <div className="grid gap-4 md:grid-cols-4">
                    <StatCard title={t('Tenants')} value={stats.tenants} href="/platform/tenants" />
                    <StatCard title={t('Ready')} value={stats.ready} href="/platform/tenants?status=ready" />
                    <StatCard title={t('Pending')} value={stats.pending} href="/platform/tenants?status=pending" />
                    <StatCard
                        title={t('Suspended')}
                        value={stats.suspended}
                        href="/platform/tenants?status=suspended"
                    />
                </div>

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
                <h2 className="text-sm font-semibold text-zinc-800">{title}</h2>
                <Link
                    href={viewAll}
                    className="text-sm text-zinc-500 underline-offset-4 hover:text-zinc-800 hover:underline"
                >
                    {t('View all')}
                </Link>
            </div>
            {rows.length === 0 ? (
                <p className="text-sm text-zinc-500">{empty}</p>
            ) : (
                <div className="overflow-x-auto rounded-xl border border-zinc-200 bg-white">
                    <table className="w-full text-sm">
                        <thead className="bg-zinc-50 text-left text-zinc-500">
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
                                <tr key={row.id} className="border-t border-zinc-100">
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
                                        className="max-w-xs truncate px-3 py-2 text-zinc-600"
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
