import { router, useForm } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useState, type FormEvent } from 'react';

import { MultiCombobox, splitList } from '@/components/combobox';
import { useConfirm } from '@/components/confirm-dialog';
import { DataTable } from '@/components/data-table';
import { FieldError, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { Badge } from '@/components/ui/badge';
import { SecretValue } from '@/components/copy-button';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Label } from '@/components/ui/label';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';
import type { Paginator } from '@/types';

type Webhook = {
    id: number;
    url: string;
    events: string;
    active: boolean;
    created_at: string;
};

type Delivery = {
    id: number;
    webhook_endpoint_id: number;
    event: string;
    status: string;
    attempt: number;
    response_status: number | null;
    error: string | null;
    created_at: string;
    endpoint?: { url: string } | null;
};

const columnHelper = createColumnHelper<Webhook>();
const deliveryHelper = createColumnHelper<Delivery>();

export default function WebhooksIndex({
    webhooks,
    deliveries,
    status = '',
    secret,
    events = [],
}: {
    events?: string[];
    webhooks: Webhook[];
    deliveries: Paginator<Delivery>;
    status?: string;
    secret?: string | null;
}) {
    const t = useT();
    const base = useBase();
    const formatDateTime = useFormatDateTime();
    const confirm = useConfirm();
    const form = useForm({ url: '', events: '*' });
    const eventOptions = useMemo(
        () => [{ value: '*', label: t('All events') }, ...events.map((e) => ({ value: e, label: e }))],
        [events, t],
    );

    function setEvents(next: string[]) {
        const added = next.find((e) => !splitList(form.data.events).includes(e));
        if (added === '*' || next.length === 0) form.setData('events', '*');
        else form.setData('events', next.filter((e) => e !== '*').join(','));
    }

    async function rotateSecret(webhook: Webhook) {
        const ok = await confirm({
            title: t('Rotate the signing secret for {url}?', { url: webhook.url }),
            description: t('Deliveries are signed with the new secret right away; the receiver must be updated.'),
            confirmLabel: t('Rotate secret'),
            destructive: true,
        });
        if (ok) router.post(`${base}/webhooks/${webhook.id}/rotate-secret`, {}, { preserveScroll: true });
    }

    async function destroy(webhook: Webhook) {
        const ok = await confirm({
            title: t('Delete the webhook for {url}?', { url: webhook.url }),
            description: t("It stops receiving events. This can't be undone."),
            confirmLabel: t('Delete'),
            destructive: true,
        });
        if (ok) router.delete(`${base}/webhooks/${webhook.id}`, { preserveScroll: true });
    }

    async function retry(delivery: Delivery) {
        const ok = await confirm({
            title: t('Send {event} again?', { event: delivery.event }),
            description: t('The receiver gets the same payload a second time.'),
            confirmLabel: t('Retry'),
        });
        if (ok) router.post(`${base}/webhooks/deliveries/${delivery.id}/retry`, {}, { preserveScroll: true });
    }
    const [filterStatus, setFilterStatus] = useState(status);
    const filtered = Boolean(status);

    const columns = useMemo(
        () => [
            columnHelper.accessor('url', {
                header: t('URL'),
                cell: (info) => <span className="break-all font-mono text-xs">{info.getValue()}</span>,
            }),
            columnHelper.accessor('events', { header: t('Events') }),
            columnHelper.accessor('created_at', {
                header: t('Created'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            columnHelper.display({
                id: 'actions',
                header: t('Actions'),
                cell: ({ row }) => (
                    <div className="flex flex-wrap gap-2">
                        <Button size="sm" variant="outline" onClick={() => rotateSecret(row.original)}>
                            {t('Rotate secret')}
                        </Button>
                        <Button size="sm" variant="destructive" onClick={() => destroy(row.original)}>
                            {t('Delete')}
                        </Button>
                    </div>
                ),
            }),
        ],
        // eslint-disable-next-line react-hooks/exhaustive-deps
        [base, formatDateTime, t],
    );

    const deliveryColumns = useMemo(
        () => [
            deliveryHelper.accessor((row) => row.endpoint?.url ?? `#${row.webhook_endpoint_id}`, {
                id: 'endpoint',
                header: t('URL'),
                cell: (info) => <span className="break-all font-mono text-xs">{info.getValue()}</span>,
            }),
            deliveryHelper.accessor('event', { header: t('Events') }),
            deliveryHelper.accessor('status', {
                header: t('Status'),
                cell: (info) => (
                    <Badge variant={info.getValue() === 'success' ? 'success' : 'secondary'}>
                        {info.getValue() === 'success' ? t('Success') : t('Failed')}
                    </Badge>
                ),
            }),
            deliveryHelper.accessor('attempt', { header: t('Attempt') }),
            deliveryHelper.accessor('response_status', {
                header: t('HTTP'),
                cell: (info) => info.getValue() ?? '—',
            }),
            deliveryHelper.accessor('error', {
                header: t('Error'),
                cell: (info) => (
                    <span className="line-clamp-2 max-w-xs text-xs text-zinc-500">{info.getValue() ?? '—'}</span>
                ),
            }),
            deliveryHelper.accessor('created_at', {
                header: t('Time'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            deliveryHelper.display({
                id: 'retry',
                header: t('Actions'),
                cell: ({ row }) =>
                    row.original.status === 'failed' ? (
                        <Button size="sm" variant="outline" onClick={() => retry(row.original)}>
                            {t('Retry')}
                        </Button>
                    ) : null,
            }),
        ],
        // eslint-disable-next-line react-hooks/exhaustive-deps
        [base, formatDateTime, t],
    );

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post(`${base}/webhooks`, { onSuccess: () => form.reset() });
    }

    function applyFilter(event: FormEvent) {
        event.preventDefault();
        router.get(
            `${base}/webhooks`,
            { status: filterStatus || undefined },
            { preserveState: true, preserveScroll: true },
        );
    }

    function clearFilter() {
        setFilterStatus('');
        router.get(`${base}/webhooks`, {}, { preserveState: true, preserveScroll: true });
    }

    return (
        <Page title={t('Webhooks')}>
            <div className="space-y-6">
                {secret ? (
                    <Card className="border-amber-200 bg-amber-50">
                        <CardHeader>
                            <CardTitle>{t('Copy this signing secret now')}</CardTitle>
                            <CardDescription>{t('It will not be shown again.')}</CardDescription>
                        </CardHeader>
                        <CardContent>
                            <SecretValue value={secret} />
                        </CardContent>
                    </Card>
                ) : null}

                <Card>
                    <CardHeader>
                        <CardTitle>{t('Add webhook')}</CardTitle>
                        <CardDescription>{t('Pick the events this endpoint receives, or all events.')}</CardDescription>
                    </CardHeader>
                    <CardContent>
                        <form className="flex flex-col gap-3 sm:flex-row sm:items-end" onSubmit={submit}>
                            <TextField
                                id="url"
                                label={t('URL')}
                                required
                                value={form.data.url}
                                onChange={(e) => form.setData('url', e.target.value)}
                                error={form.errors.url}
                            />
                            <div className="space-y-2 sm:min-w-72 sm:flex-1">
                                <Label htmlFor="events">{t('Events')}</Label>
                                <MultiCombobox
                                    id="events"
                                    options={eventOptions}
                                    value={splitList(form.data.events)}
                                    onChange={setEvents}
                                    invalid={Boolean(form.errors.events)}
                                />
                                <FieldError message={form.errors.events} />
                            </div>
                            <Button disabled={form.processing}>{t('Create')}</Button>
                        </form>
                    </CardContent>
                </Card>

                <DataTable columns={columns} data={webhooks} empty={t('No webhooks yet.')} />

                <div className="space-y-3">
                    <div className="flex flex-wrap items-end justify-between gap-3">
                        <h2 className="text-lg font-semibold">{t('Recent deliveries')}</h2>
                        <form className="flex flex-wrap items-end gap-2" onSubmit={applyFilter}>
                            <div className="space-y-1">
                                <Label htmlFor="delivery-status">{t('Status')}</Label>
                                <select
                                    id="delivery-status"
                                    className="flex h-9 min-w-36 rounded-md border border-zinc-200 bg-white px-3 text-sm"
                                    value={filterStatus}
                                    onChange={(e) => setFilterStatus(e.target.value)}
                                >
                                    <option value="">{t('All statuses')}</option>
                                    <option value="success">{t('Success')}</option>
                                    <option value="failed">{t('Failed')}</option>
                                </select>
                            </div>
                            <Button type="submit" size="sm">
                                {t('Filter')}
                            </Button>
                            <Button type="button" size="sm" variant="outline" onClick={clearFilter}>
                                {t('Clear')}
                            </Button>
                        </form>
                    </div>
                    <DataTable
                        columns={deliveryColumns}
                        data={deliveries.data}
                        empty={filtered ? t('No results match your filters.') : t('No deliveries yet.')}
                    />
                    <Pagination paginator={deliveries} />
                </div>
            </div>
        </Page>
    );
}
