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
import { listEmptyMessage, useListQuery } from '@/lib/list-query';
import { useTimezone } from '@/lib/timezone';
import { useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import type { CursorPaginator, OperationLog } from '@/types';

const columnHelper = createColumnHelper<OperationLog>();

const METHOD_OPTIONS = ['', 'GET', 'POST', 'PUT', 'PATCH', 'DELETE'];

function formatValue(value: unknown): string {
    if (value === null || value === undefined || value === '') return '—';
    if (typeof value === 'string' || typeof value === 'number' || typeof value === 'boolean') return String(value);
    return JSON.stringify(value);
}

/** Summarize oplog before/after/input JSON for the table cell. */
function summarizeChanges(raw: string): string {
    try {
        const parsed = JSON.parse(raw) as {
            before?: Record<string, unknown>;
            after?: Record<string, unknown>;
            input?: Record<string, unknown>;
        };
        const parts: string[] = [];
        const before = parsed.before ?? {};
        const after = parsed.after ?? {};
        const diffKeys = [...new Set([...Object.keys(before), ...Object.keys(after)])].filter(
            (key) => JSON.stringify(before[key]) !== JSON.stringify(after[key]),
        );
        if (diffKeys.length > 0) {
            parts.push(...diffKeys.map((key) => `${key}: ${formatValue(before[key])} → ${formatValue(after[key])}`));
        }
        if (parsed.input && Object.keys(parsed.input).length > 0) {
            const inputBits = Object.entries(parsed.input).map(([key, value]) => `${key}=${formatValue(value)}`);
            parts.push(inputBits.join(', '));
        }
        return parts.length > 0 ? parts.join('; ') : raw;
    } catch {
        return raw;
    }
}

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
    const { busy, run } = useVisitLock();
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
            columnHelper.accessor((row) => row.user?.email ?? '-', {
                id: 'user',
                header: t('User'),
            }),
            columnHelper.accessor('ip', {
                header: t('IP'),
                cell: (info) => info.getValue() || '-',
            }),
            columnHelper.accessor('status', {
                header: t('Status'),
                cell: (info) => (
                    <span className={info.getValue() >= 400 ? 'text-red-600' : 'text-zinc-700 dark:text-zinc-300'}>
                        {info.getValue()}
                    </span>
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
                    const summary = summarizeChanges(value);
                    return (
                        <span
                            className="block max-w-sm truncate font-mono text-[11px] text-zinc-600 dark:text-zinc-400"
                            title={value}
                        >
                            {summary}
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
                        disabled={busy}
                        onClick={() =>
                            run((opts) => router.post(`${base}/operation-logs/exports${queryString}`, {}, opts))
                        }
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
                            <SelectTrigger id="method" className="w-full sm:w-28">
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
                            className="w-full sm:w-40"
                        />
                    </FilterField>
                    <FilterField id="email" label={t('Email')}>
                        <Input
                            id="email"
                            type="search"
                            value={list.values.email}
                            onChange={(e) => list.set({ email: e.target.value }, true)}
                            placeholder="admin@"
                            className="w-full sm:w-40"
                        />
                    </FilterField>
                    <FilterField id="ip" label={t('IP')}>
                        <Input
                            id="ip"
                            type="search"
                            value={list.values.ip}
                            onChange={(e) => list.set({ ip: e.target.value }, true)}
                            className="w-full sm:w-32"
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
                            className="w-full sm:w-24"
                        />
                    </FilterField>
                </ListFilters>
                <DataTable
                    columns={columns}
                    data={logs.data ?? []}
                    onRefresh={list.refresh}
                    loading={list.pending}
                    empty={listEmptyMessage(t, list, { empty: t('No results.') })}
                />
                <Pagination paginator={logs} />
            </div>
        </Page>
    );
}
