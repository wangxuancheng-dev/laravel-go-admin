import { router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useState, type FormEvent } from 'react';

import { DataTable } from '@/components/data-table';
import { Pagination } from '@/components/pagination';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Page } from '@/components/page';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useTimezone } from '@/lib/timezone';
import { useBase } from '@/lib/utils';
import type { OperationLog, Paginator } from '@/types';

const columnHelper = createColumnHelper<OperationLog>();

export default function LogsIndex({ logs, day = '' }: { logs: Paginator<OperationLog>; day?: string; tz?: string }) {
    const t = useT();
    const base = useBase();
    const timezone = useTimezone();
    const formatDateTime = useFormatDateTime();
    const [filterDay, setFilterDay] = useState(day);

    const columns = useMemo(
        () => [
            columnHelper.accessor('id', { header: 'ID' }),
            columnHelper.accessor('method', {
                header: t('Method'),
                cell: (info) => <Badge variant="secondary">{info.getValue()}</Badge>,
            }),
            columnHelper.accessor('path', {
                header: t('Path'),
                cell: (info) => <span className="font-mono text-xs">{info.getValue()}</span>,
            }),
            columnHelper.accessor((row) => row.user?.email ?? '-', { id: 'user', header: t('User') }),
            columnHelper.accessor('ip', { header: 'IP', cell: (info) => info.getValue() || '-' }),
            columnHelper.accessor('status', {
                header: t('Status'),
                cell: (info) => (
                    <span className={info.getValue() >= 400 ? 'text-red-600' : 'text-zinc-700'}>{info.getValue()}</span>
                ),
            }),
            columnHelper.accessor('created_at', {
                header: t('Time'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            columnHelper.accessor((row) => row.changes ?? '', {
                id: 'changes',
                header: t('Changes'),
                cell: (info) => {
                    const value = info.getValue();
                    if (!value) return '-';
                    return (
                        <span className="block max-w-xs truncate font-mono text-[11px] text-zinc-500" title={value}>
                            {value}
                        </span>
                    );
                },
            }),
        ],
        [t, formatDateTime],
    );

    function applyFilter(event: FormEvent) {
        event.preventDefault();
        router.get(`${base}/operation-logs`, { day: filterDay || undefined, tz: timezone }, { preserveState: true });
    }

    function clearFilter() {
        setFilterDay('');
        router.get(`${base}/operation-logs`, {}, { preserveState: true });
    }

    const exportHref = (() => {
        const params = new URLSearchParams();
        if (filterDay) params.set('day', filterDay);
        params.set('tz', timezone);
        const q = params.toString();
        return `${base}/operation-logs/export${q ? `?${q}` : ''}`;
    })();

    return (
        <Page
            title={t('Operation logs')}
            actions={
                <div className="flex flex-wrap gap-2">
                    <Button asChild variant="outline">
                        <a href={exportHref}>{t('Export CSV')}</a>
                    </Button>
                    <Button
                        variant="outline"
                        onClick={() =>
                            router.post(
                                `${base}/operation-logs/exports${exportHref.includes('?') ? exportHref.slice(exportHref.indexOf('?')) : ''}`,
                            )
                        }
                    >
                        {t('Queue export')}
                    </Button>
                </div>
            }
        >
            <div className="space-y-4">
                <form className="flex flex-wrap items-end gap-3" onSubmit={applyFilter}>
                    <div className="space-y-1">
                        <Label htmlFor="day">{t('Day')}</Label>
                        <Input id="day" type="date" value={filterDay} onChange={(e) => setFilterDay(e.target.value)} />
                    </div>
                    <Button type="submit">{t('Filter')}</Button>
                    <Button type="button" variant="outline" onClick={clearFilter}>
                        {t('Clear')}
                    </Button>
                </form>
                <DataTable columns={columns} data={logs.data ?? []} />
                <Pagination paginator={logs} />
            </div>
        </Page>
    );
}
