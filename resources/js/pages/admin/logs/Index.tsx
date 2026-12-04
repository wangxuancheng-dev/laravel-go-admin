import { router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { DateTimePicker } from '@/components/date-picker';
import { FilterField, ListFilters } from '@/components/list-filters';
import { Pagination } from '@/components/pagination';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Page } from '@/components/page';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useListQuery } from '@/lib/list-query';
import { useTimezone } from '@/lib/timezone';
import { useBase } from '@/lib/utils';
import type { CursorPaginator, OperationLog } from '@/types';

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
    logs: CursorPaginator<OperationLog>;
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
    const list = useListQuery(
        `${base}/operation-logs`,
        { from, to, method, path, email, ip, status },
        { fixed: { tz: timezone } },
    );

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

    const queryString = `?${new URLSearchParams(list.params).toString()}`;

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
                <ListFilters
                    list={list}
                    fields={{
                        from: { label: t('From') },
                        to: { label: t('To') },
                        method: { label: t('Method') },
                        path: { label: t('Path') },
                        email: { label: t('Email') },
                        ip: { label: t('IP') },
                        status: { label: t('Status') },
                    }}
                >
                    <FilterField id="from" label={t('From')}>
                        <DateTimePicker id="from" value={list.values.from} onChange={(from) => list.set({ from })} />
                    </FilterField>
                    <FilterField id="to" label={t('To')}>
                        <DateTimePicker id="to" value={list.values.to} onChange={(to) => list.set({ to })} />
                    </FilterField>
                    <FilterField id="method" label={t('Method')}>
                        <Select
                            value={list.values.method || '__all__'}
                            onValueChange={(method) => list.set({ method: method === '__all__' ? '' : method })}
                        >
                            <SelectTrigger id="method" className="w-28">
                                <SelectValue placeholder={t('All methods')} />
                            </SelectTrigger>
                            <SelectContent>
                                <SelectItem value="__all__">{t('All methods')}</SelectItem>
                                {METHOD_OPTIONS.filter(Boolean).map((value) => (
                                    <SelectItem key={value} value={value}>
                                        {value}
                                    </SelectItem>
                                ))}
                            </SelectContent>
                        </Select>
                    </FilterField>
                    <FilterField id="path" label={t('Path')}>
                        <Input
                            id="path"
                            type="search"
                            value={list.values.path}
                            onChange={(e) => list.set({ path: e.target.value }, true)}
                            placeholder="/users"
                            className="w-40"
                        />
                    </FilterField>
                    <FilterField id="email" label={t('Email')}>
                        <Input
                            id="email"
                            type="search"
                            value={list.values.email}
                            onChange={(e) => list.set({ email: e.target.value }, true)}
                            placeholder="admin@"
                            className="w-40"
                        />
                    </FilterField>
                    <FilterField id="ip" label={t('IP')}>
                        <Input
                            id="ip"
                            type="search"
                            value={list.values.ip}
                            onChange={(e) => list.set({ ip: e.target.value }, true)}
                            className="w-32"
                        />
                    </FilterField>
                    <FilterField id="status" label={t('Status')}>
                        <Input
                            id="status"
                            type="search"
                            inputMode="numeric"
                            value={list.values.status}
                            onChange={(e) => list.set({ status: e.target.value }, true)}
                            placeholder="200"
                            className="w-24"
                        />
                    </FilterField>
                </ListFilters>
                <DataTable
                    columns={columns}
                    data={logs.data ?? []}
                    empty={list.active.length > 0 ? t('No results match your filters.') : t('No results.')}
                />
                <Pagination paginator={logs} />
            </div>
        </Page>
    );
}
