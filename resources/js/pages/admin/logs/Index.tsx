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

const METHOD_OPTIONS = ['', 'GET', 'POST', 'PUT', 'PATCH', 'DELETE'];

export default function LogsIndex({
    logs,
    from = '',
    to = '',
    method = '',
    path = '',
    email = '',
    ip = '',
    status = '',
}: {
    logs: Paginator<OperationLog>;
    from?: string;
    to?: string;
    day?: string;
    tz?: string;
    method?: string;
    path?: string;
    email?: string;
    ip?: string;
    status?: string;
}) {
    const t = useT();
    const base = useBase();
    const timezone = useTimezone();
    const formatDateTime = useFormatDateTime();
    const [filterFrom, setFilterFrom] = useState(from);
    const [filterTo, setFilterTo] = useState(to);
    const [filterMethod, setFilterMethod] = useState(method);
    const [filterPath, setFilterPath] = useState(path);
    const [filterEmail, setFilterEmail] = useState(email);
    const [filterIP, setFilterIP] = useState(ip);
    const [filterStatus, setFilterStatus] = useState(status);

    const columns = useMemo(
        () => [
            columnHelper.accessor('id', { header: t('ID') }),
            columnHelper.accessor('method', {
                header: t('Method'),
                cell: (info) => <Badge variant="secondary">{info.getValue()}</Badge>,
            }),
            columnHelper.accessor('path', {
                header: t('Path'),
                cell: (info) => <span className="font-mono text-xs">{info.getValue()}</span>,
            }),
            columnHelper.accessor((row) => row.user?.email ?? '-', { id: 'user', header: t('User') }),
            columnHelper.accessor('ip', { header: t('IP'), cell: (info) => info.getValue() || '-' }),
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

    function filterParams() {
        return {
            from: filterFrom || undefined,
            to: filterTo || undefined,
            method: filterMethod || undefined,
            path: filterPath || undefined,
            email: filterEmail || undefined,
            ip: filterIP || undefined,
            status: filterStatus || undefined,
            tz: timezone,
        };
    }

    function applyFilter(event: FormEvent) {
        event.preventDefault();
        router.get(`${base}/operation-logs`, filterParams(), { preserveState: true });
    }

    function clearFilter() {
        setFilterFrom('');
        setFilterTo('');
        setFilterMethod('');
        setFilterPath('');
        setFilterEmail('');
        setFilterIP('');
        setFilterStatus('');
        router.get(`${base}/operation-logs`, {}, { preserveState: true });
    }

    const queryString = (() => {
        const params = new URLSearchParams();
        Object.entries(filterParams()).forEach(([key, value]) => {
            if (value) params.set(key, String(value));
        });
        const q = params.toString();
        return q ? `?${q}` : '';
    })();

    return (
        <Page
            title={t('Operation logs')}
            actions={
                <div className="flex flex-wrap gap-2">
                    <Button asChild variant="outline">
                        <a href={`${base}/operation-logs/export${queryString}`}>{t('Export CSV')}</a>
                    </Button>
                    <Button
                        variant="outline"
                        onClick={() => router.post(`${base}/operation-logs/exports${queryString}`)}
                    >
                        {t('Queue export')}
                    </Button>
                </div>
            }
        >
            <div className="space-y-4">
                <form className="flex flex-wrap items-end gap-3" onSubmit={applyFilter}>
                    <div className="space-y-1">
                        <Label htmlFor="from">{t('From')}</Label>
                        <Input
                            id="from"
                            type="datetime-local"
                            step={60}
                            value={filterFrom}
                            onChange={(e) => setFilterFrom(e.target.value)}
                        />
                    </div>
                    <div className="space-y-1">
                        <Label htmlFor="to">{t('To')}</Label>
                        <Input
                            id="to"
                            type="datetime-local"
                            step={60}
                            value={filterTo}
                            onChange={(e) => setFilterTo(e.target.value)}
                        />
                    </div>
                    <div className="space-y-1">
                        <Label htmlFor="method">{t('Method')}</Label>
                        <select
                            id="method"
                            className="flex h-9 w-28 rounded-md border border-zinc-200 bg-white px-3 text-sm"
                            value={filterMethod}
                            onChange={(e) => setFilterMethod(e.target.value)}
                        >
                            {METHOD_OPTIONS.map((value) => (
                                <option key={value || 'all'} value={value}>
                                    {value || t('All methods')}
                                </option>
                            ))}
                        </select>
                    </div>
                    <div className="space-y-1">
                        <Label htmlFor="path">{t('Path')}</Label>
                        <Input
                            id="path"
                            type="search"
                            value={filterPath}
                            onChange={(e) => setFilterPath(e.target.value)}
                            placeholder="/users"
                            className="w-40"
                        />
                    </div>
                    <div className="space-y-1">
                        <Label htmlFor="email">{t('Email')}</Label>
                        <Input
                            id="email"
                            type="search"
                            value={filterEmail}
                            onChange={(e) => setFilterEmail(e.target.value)}
                            placeholder="admin@"
                            className="w-40"
                        />
                    </div>
                    <div className="space-y-1">
                        <Label htmlFor="ip">{t('IP')}</Label>
                        <Input
                            id="ip"
                            type="search"
                            value={filterIP}
                            onChange={(e) => setFilterIP(e.target.value)}
                            className="w-32"
                        />
                    </div>
                    <div className="space-y-1">
                        <Label htmlFor="status">{t('Status')}</Label>
                        <Input
                            id="status"
                            type="search"
                            inputMode="numeric"
                            value={filterStatus}
                            onChange={(e) => setFilterStatus(e.target.value)}
                            placeholder="200"
                            className="w-24"
                        />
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
