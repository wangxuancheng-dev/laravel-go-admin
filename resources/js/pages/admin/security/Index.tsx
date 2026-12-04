import { router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { FilterField, ListFilters } from '@/components/list-filters';
import { Pagination } from '@/components/pagination';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Page } from '@/components/page';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useListQuery } from '@/lib/list-query';
import { useTimezone } from '@/lib/timezone';
import { useBase } from '@/lib/utils';
import type { CursorPaginator } from '@/types';

type SecurityLog = {
    id: number;
    event: string;
    email?: string | null;
    ip?: string | null;
    meta?: string | null;
    created_at: string;
    user?: { email?: string } | null;
};

const columnHelper = createColumnHelper<SecurityLog>();

const EVENT_OPTIONS = [
    '',
    'login.success',
    'login.failed',
    'logout',
    'two_factor.challenge',
    'two_factor.success',
    'two_factor.failed',
    'impersonation',
    'passkey.register',
    'passkey.login',
    'passkey.failed',
];

export default function SecurityLogsIndex({
    logs,
    from = '',
    to = '',
    event = '',
    email = '',
    ip = '',
}: {
    logs: CursorPaginator<SecurityLog>;
    from?: string;
    to?: string;
    day?: string;
    tz?: string;
    event?: string;
    email?: string;
    ip?: string;
}) {
    const t = useT();
    const base = useBase();
    const timezone = useTimezone();
    const formatDateTime = useFormatDateTime();
    const list = useListQuery(`${base}/security-logs`, { from, to, event, email, ip }, { fixed: { tz: timezone } });

    const columns = useMemo(
        () => [
            columnHelper.accessor('event', {
                header: t('Event'),
                cell: (info) => t(info.getValue()),
            }),
            columnHelper.accessor((row) => row.email || row.user?.email || '-', { id: 'email', header: t('Email') }),
            columnHelper.accessor('ip', { header: t('IP'), cell: (info) => info.getValue() || '-' }),
            columnHelper.accessor('created_at', {
                header: t('Time'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            columnHelper.accessor((row) => row.meta ?? '', {
                id: 'meta',
                header: t('Details'),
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

    const exportHref = `${base}/security-logs/export?${new URLSearchParams(list.params).toString()}`;

    return (
        <Page
            title={t('Security logs')}
            actions={
                <div className="flex flex-wrap gap-2">
                    <Button
                        variant="outline"
                        onClick={() =>
                            router.post(
                                `${base}/security-logs/exports${exportHref.includes('?') ? exportHref.slice(exportHref.indexOf('?')) : ''}`,
                            )
                        }
                    >
                        {t('Queue export')}
                    </Button>
                    <Button asChild variant="outline">
                        <a href={exportHref}>{t('Export CSV')}</a>
                    </Button>
                </div>
            }
        >
            <div className="space-y-4">
                <p className="text-sm text-zinc-600">
                    {t('Login, logout, 2FA, passkey, and impersonation events. Kept longer than operation logs.')}
                </p>
                <ListFilters
                    list={list}
                    fields={{
                        from: { label: t('From') },
                        to: { label: t('To') },
                        event: { label: t('Event'), display: (value) => t(value) },
                        email: { label: t('Email') },
                        ip: { label: t('IP') },
                    }}
                >
                    <FilterField id="from" label={t('From')}>
                        <Input
                            id="from"
                            type="datetime-local"
                            step={60}
                            value={list.values.from}
                            onChange={(e) => list.set({ from: e.target.value })}
                        />
                    </FilterField>
                    <FilterField id="to" label={t('To')}>
                        <Input
                            id="to"
                            type="datetime-local"
                            step={60}
                            value={list.values.to}
                            onChange={(e) => list.set({ to: e.target.value })}
                        />
                    </FilterField>
                    <FilterField id="event" label={t('Event')}>
                        <select
                            id="event"
                            className="flex h-9 w-44 rounded-md border border-zinc-200 bg-white px-3 text-sm"
                            value={list.values.event}
                            onChange={(e) => list.set({ event: e.target.value })}
                        >
                            {EVENT_OPTIONS.map((value) => (
                                <option key={value || 'all'} value={value}>
                                    {value ? t(value) : t('All events')}
                                </option>
                            ))}
                        </select>
                    </FilterField>
                    <FilterField id="email" label={t('Email')}>
                        <Input
                            id="email"
                            type="search"
                            value={list.values.email}
                            onChange={(e) => list.set({ email: e.target.value }, true)}
                            placeholder={t('admin@')}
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
