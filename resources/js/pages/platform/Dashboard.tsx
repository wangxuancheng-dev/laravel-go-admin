import { Link } from '@inertiajs/react';

import { StatCard } from '@/components/stat-card';
import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { useFormatDateTime, useT } from '@/lib/i18n';
import type { TenantOperation, TenantOperationKind } from '@/types';

const kindLabels: Record<TenantOperationKind, string> = {
    migrate: 'Migrate',
    backup: 'Back up',
    restore: 'Restore',
    delete: 'Delete',
};

const statusLabels: Record<string, string> = {
    queued: 'Queued',
    running: 'Running',
    succeeded: 'Succeeded',
    failed: 'Failed',
};

export default function PlatformDashboard({
    stats,
    active_ops: activeOps = [],
    failed_ops: failedOps = [],
}: {
    stats: { tenants: number; ready: number; pending: number; suspended: number };
    active_ops?: TenantOperation[];
    failed_ops?: (TenantOperation & { tenant_code?: string })[];
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();

    return (
        <Page title={t('Platform dashboard')}>
            <div className="space-y-6">
                <div className="grid gap-4 md:grid-cols-4">
                    <StatCard title={t('Tenants')} value={stats.tenants} />
                    <StatCard title={t('Ready')} value={stats.ready} />
                    <StatCard title={t('Pending')} value={stats.pending} />
                    <StatCard title={t('Suspended')} value={stats.suspended} />
                </div>

                <OpsSection
                    title={t('Active operations')}
                    empty={t('No queued or running operations.')}
                    rows={activeOps}
                    formatDateTime={formatDateTime}
                    t={t}
                />
                <OpsSection
                    title={t('Recent failures')}
                    empty={t('No recent failed operations.')}
                    rows={failedOps}
                    formatDateTime={formatDateTime}
                    t={t}
                    failed
                />
            </div>
        </Page>
    );
}

function OpsSection({
    title,
    empty,
    rows,
    formatDateTime,
    t,
    failed,
}: {
    title: string;
    empty: string;
    rows: (TenantOperation & { tenant_code?: string; tenant_id?: number })[];
    formatDateTime: (value?: string | null) => string;
    t: (key: string) => string;
    failed?: boolean;
}) {
    return (
        <section className="space-y-3">
            <h2 className="text-sm font-semibold text-zinc-800">{title}</h2>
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
                                    <td className="px-3 py-2">
                                        {t(kindLabels[row.kind as TenantOperationKind] ?? row.kind)}
                                    </td>
                                    <td className="px-3 py-2">
                                        <Badge
                                            variant="secondary"
                                            className={
                                                failed ? 'border-transparent bg-red-100 text-red-800' : undefined
                                            }
                                        >
                                            {t(statusLabels[row.status] ?? row.status)}
                                        </Badge>
                                    </td>
                                    <td className="max-w-xs truncate px-3 py-2 text-zinc-600">{row.message || '—'}</td>
                                    <td className="px-3 py-2">{formatDateTime(row.created_at)}</td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                </div>
            )}
        </section>
    );
}
