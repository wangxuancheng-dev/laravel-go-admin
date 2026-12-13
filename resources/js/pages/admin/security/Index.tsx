import { router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { Combobox } from '@/components/combobox';
import { CopyableSnippet } from '@/components/copy-button';
import { DataTable } from '@/components/data-table';
import { DateTimePicker } from '@/components/date-picker';
import { FilterField, ListFilters } from '@/components/list-filters';
import { Pagination } from '@/components/pagination';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Page } from '@/components/page';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { listEmptyMessage, useListQuery } from '@/lib/list-query';
import { useTimezone } from '@/lib/timezone';
import { useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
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

export default function SecurityLogsIndex({
    logs,
    from = '',
    to = '',
    event = '',
    email = '',
    ip = '',
    events,
}: {
    logs: CursorPaginator<SecurityLog>;
    from?: string;
    to?: string;
    tz?: string;
    event?: string;
    email?: string;
    ip?: string;
    /** Every event the server records (models.SecEvents). */
    events: string[];
}) {
    const t = useT();
    const base = useBase();
    const timezone = useTimezone();
    const formatDateTime = useFormatDateTime();
    const { busy, run } = useVisitLock();
    const list = useListQuery(`${base}/security-logs`, { from, to, event, email, ip }, { fixed: { tz: timezone } });

    const columns = useMemo(
        () => [
            columnHelper.accessor('event', {
                header: t('Event'),
                cell: (info) => t(info.getValue()),
            }),
            columnHelper.accessor((row) => row.email || row.user?.email || '-', {
                id: 'email',
                header: t('Email'),
            }),
            columnHelper.accessor('ip', {
                header: t('IP'),
                cell: (info) => info.getValue() || '-',
            }),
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
                    return <CopyableSnippet value={value} className="max-w-xs" />;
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
                        disabled={busy}
                        onClick={() =>
                            run((opts) =>
                                router.post(
                                    `${base}/security-logs/exports${exportHref.includes('?') ? exportHref.slice(exportHref.indexOf('?')) : ''}`,
                                    {},
                                    opts,
                                ),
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
            <div className="space-y-2">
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
                        <DateTimePicker
                            id="from"
                            className="h-8 w-full min-w-0 sm:w-48"
                            value={list.values.from}
                            onChange={(from) => list.set({ from })}
                        />
                    </FilterField>
                    <FilterField id="to" label={t('To')}>
                        <DateTimePicker
                            id="to"
                            className="h-8 w-full min-w-0 sm:w-48"
                            value={list.values.to}
                            onChange={(to) => list.set({ to })}
                        />
                    </FilterField>
                    <FilterField id="event" label={t('Event')}>
                        <Combobox
                            id="event"
                            className="h-8 min-h-8 w-full sm:w-48"
                            clearable
                            placeholder={t('All events')}
                            options={events.map((value) => ({ value, label: t(value) }))}
                            value={list.values.event}
                            onChange={(event) => list.set({ event })}
                        />
                    </FilterField>
                    <FilterField id="email" label={t('Email')}>
                        <Input
                            id="email"
                            type="search"
                            value={list.values.email}
                            onChange={(e) => list.set({ email: e.target.value }, true)}
                            placeholder={t('admin@')}
                            className="h-8 w-full sm:w-48"
                        />
                    </FilterField>
                    <FilterField id="ip" label={t('IP')}>
                        <Input
                            id="ip"
                            type="search"
                            value={list.values.ip}
                            onChange={(e) => list.set({ ip: e.target.value }, true)}
                            className="h-8 w-full sm:w-40"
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
