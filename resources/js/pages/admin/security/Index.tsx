import { router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useState, type FormEvent } from 'react';

import { DataTable } from '@/components/data-table';
import { Pagination } from '@/components/pagination';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Page } from '@/components/page';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useTimezone } from '@/lib/timezone';
import { useBase } from '@/lib/utils';
import type { Paginator } from '@/types';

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
    logs: Paginator<SecurityLog>;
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
    const [filterFrom, setFilterFrom] = useState(from);
    const [filterTo, setFilterTo] = useState(to);
    const [filterEvent, setFilterEvent] = useState(event);
    const [filterEmail, setFilterEmail] = useState(email);
    const [filterIP, setFilterIP] = useState(ip);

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

    function filterParams() {
        return {
            from: filterFrom || undefined,
            to: filterTo || undefined,
            event: filterEvent || undefined,
            email: filterEmail || undefined,
            ip: filterIP || undefined,
            tz: timezone,
        };
    }

    function applyFilter(event: FormEvent) {
        event.preventDefault();
        router.get(`${base}/security-logs`, filterParams(), { preserveState: true });
    }

    function clearFilter() {
        setFilterFrom('');
        setFilterTo('');
        setFilterEvent('');
        setFilterEmail('');
        setFilterIP('');
        router.get(`${base}/security-logs`, {}, { preserveState: true });
    }

    const exportHref = (() => {
        const params = new URLSearchParams();
        Object.entries(filterParams()).forEach(([key, value]) => {
            if (value) params.set(key, String(value));
        });
        const q = params.toString();
        return `${base}/security-logs/export${q ? `?${q}` : ''}`;
    })();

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
                        <Label htmlFor="event">{t('Event')}</Label>
                        <select
                            id="event"
                            className="flex h-9 w-44 rounded-md border border-zinc-200 bg-white px-3 text-sm"
                            value={filterEvent}
                            onChange={(e) => setFilterEvent(e.target.value)}
                        >
                            {EVENT_OPTIONS.map((value) => (
                                <option key={value || 'all'} value={value}>
                                    {value ? t(value) : t('All events')}
                                </option>
                            ))}
                        </select>
                    </div>
                    <div className="space-y-1">
                        <Label htmlFor="email">{t('Email')}</Label>
                        <Input
                            id="email"
                            type="search"
                            value={filterEmail}
                            onChange={(e) => setFilterEmail(e.target.value)}
                            placeholder={t('admin@')}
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
