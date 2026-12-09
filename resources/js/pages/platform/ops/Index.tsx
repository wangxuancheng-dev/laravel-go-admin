import { router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useState } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { DataTable } from '@/components/data-table';
import { filterSelectClass } from '@/components/list-filters';
import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

type OpsAction = {
    id: string;
    title: string;
    description: string;
    has_store?: boolean;
};

type MigrationRow = {
    name: string;
    batch: number;
    pending: boolean;
};

const migrationColumn = createColumnHelper<MigrationRow>();

export default function PlatformOpsIndex({
    actions,
    cache_store: cacheStore,
    migrations,
}: {
    actions: OpsAction[];
    cache_store: string;
    migrations: MigrationRow[];
}) {
    const t = useT();
    const manage = useCan()('platform.tenants.manage');
    const confirm = useConfirm();
    const { busy, confirmThen } = useVisitLock();
    const [store, setStore] = useState('');

    const pendingCount = useMemo(() => migrations.filter((row) => row.pending).length, [migrations]);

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
            <div className="space-y-8">
                <section className="space-y-4">
                    <h2 className="text-sm font-medium text-zinc-900 dark:text-zinc-50">{t('Safe actions')}</h2>
                    <div className="divide-y rounded-lg border border-zinc-200 dark:border-zinc-800">
                        {actions.map((action) => (
                            <div
                                key={action.id}
                                className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between"
                            >
                                <div className="space-y-1">
                                    <div className="font-medium">{t(action.title)}</div>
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
                </section>

                <section className="space-y-4">
                    <div className="flex flex-wrap items-baseline justify-between gap-2">
                        <h2 className="text-sm font-medium text-zinc-900 dark:text-zinc-50">{t('Migration status')}</h2>
                        <span className="text-xs text-zinc-500 dark:text-zinc-400">
                            {pendingCount > 0
                                ? t('{count} pending', { count: pendingCount })
                                : t('All migrations have run')}
                        </span>
                    </div>
                    <DataTable columns={migrationColumns} data={migrations} empty={t('No migrations registered.')} />
                </section>
            </div>
        </Page>
    );
}
