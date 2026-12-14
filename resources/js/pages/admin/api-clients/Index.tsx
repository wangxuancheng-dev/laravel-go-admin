import { router, useForm } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useState, type FormEvent } from 'react';

import { splitList } from '@/components/combobox';
import { SecretValue } from '@/components/copy-button';
import { DataTable } from '@/components/data-table';
import { MultiComboboxField, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

import { AllowedIpsDialog, AllowedIpsField, ipList } from './AllowedIpsDialog';

type Client = {
    id: number;
    name: string;
    scopes: string;
    allowed_ips: string;
    last_denied: { ip: string; at: string } | null;
    user_id: number | null;
    last_used_at: string | null;
    created_at: string;
};

const columnHelper = createColumnHelper<Client>();

export default function ApiClientsIndex({
    clients,
    plain,
    scopes = [],
}: {
    clients: Client[];
    plain?: string | null;
    scopes?: string[];
}) {
    const t = useT();
    const base = useBase();
    const formatDateTime = useFormatDateTime();
    const { busy, confirmThen } = useVisitLock();
    const form = useForm({
        name: '',
        scopes: '*',
        service: false,
        allowed_ips: '',
    });
    form.transform((data) => ({
        ...data,
        allowed_ips: ipList(data.allowed_ips),
    }));
    const [editingIps, setEditingIps] = useState<Client | null>(null);
    const scopeOptions = useMemo(
        () => [{ value: '*', label: t('All scopes (unrestricted)') }, ...scopes.map((s) => ({ value: s, label: s }))],
        [scopes, t],
    );

    function setScopes(next: string[]) {
        const added = next.find((s) => !splitList(form.data.scopes).includes(s));
        if (added === '*' || next.length === 0) form.setData('scopes', '*');
        else form.setData('scopes', next.filter((s) => s !== '*').join(','));
    }

    async function rotate(client: Client) {
        await confirmThen(
            {
                title: t('Rotate the key for "{name}"?', { name: client.name }),
                description: t('The current key stops working immediately. Integrations using it must be updated.'),
                confirmLabel: t('Rotate key'),
                destructive: true,
            },
            (opts) => router.post(`${base}/api-clients/${client.id}/rotate`, {}, opts),
        );
    }

    async function allowDenied(client: Client, ip: string) {
        await confirmThen(
            {
                title: t('Allow {ip} for "{name}"?', { ip, name: client.name }),
                description: t('Requests from this address with this key will be accepted.'),
                confirmLabel: t('Allow'),
            },
            (opts) =>
                router.put(
                    `${base}/api-clients/${client.id}`,
                    { allowed_ips: [...splitList(client.allowed_ips), ip].join(',') },
                    { ...opts, preserveScroll: true },
                ),
        );
    }

    async function revoke(client: Client) {
        await confirmThen(
            {
                title: t('Revoke "{name}"?', { name: client.name }),
                description: t("Requests with this key are rejected immediately. This can't be undone."),
                confirmLabel: t('Revoke'),
                destructive: true,
            },
            (opts) => router.delete(`${base}/api-clients/${client.id}`, opts),
        );
    }

    const columns = useMemo(
        () => [
            columnHelper.accessor('name', { header: t('Name') }),
            columnHelper.accessor('scopes', { header: t('Scopes') }),
            columnHelper.accessor('user_id', {
                header: t('Type'),
                cell: (info) => (
                    <Badge variant="secondary">
                        {info.getValue() == null ? t('Service account') : t('User-linked')}
                    </Badge>
                ),
            }),
            columnHelper.accessor('allowed_ips', {
                header: t('Allowed IPs'),
                cell: (info) =>
                    info.getValue() ? (
                        <span className="font-mono text-xs">{splitList(info.getValue()).join(', ')}</span>
                    ) : (
                        <span className="text-zinc-500">{t('Any')}</span>
                    ),
            }),
            columnHelper.accessor('last_denied', {
                header: t('Last refused'),
                cell: ({ row }) => {
                    const denied = row.original.last_denied;
                    if (!denied) return null;
                    return (
                        <div className="flex flex-col items-start gap-1">
                            <span className="font-mono text-xs">{denied.ip}</span>
                            <span className="text-xs text-zinc-500">{formatDateTime(denied.at)}</span>
                            {splitList(row.original.allowed_ips).includes(denied.ip) ? null : (
                                <Button
                                    size="sm"
                                    variant="outline"
                                    disabled={busy}
                                    onClick={() => allowDenied(row.original, denied.ip)}
                                >
                                    {t('Allow')}
                                </Button>
                            )}
                        </div>
                    );
                },
            }),
            columnHelper.accessor('created_at', {
                header: t('Created'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            columnHelper.accessor('last_used_at', {
                header: t('Last used'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            columnHelper.display({
                id: 'actions',
                header: t('Actions'),
                cell: ({ row }) => (
                    <div className="flex flex-wrap gap-2">
                        <Button size="sm" variant="outline" disabled={busy} onClick={() => setEditingIps(row.original)}>
                            {t('Allowed IPs')}
                        </Button>
                        <Button size="sm" variant="outline" disabled={busy} onClick={() => rotate(row.original)}>
                            {t('Rotate key')}
                        </Button>
                        <Button size="sm" variant="destructive" disabled={busy} onClick={() => revoke(row.original)}>
                            {t('Revoke')}
                        </Button>
                    </div>
                ),
            }),
        ],
        // eslint-disable-next-line react-hooks/exhaustive-deps
        [base, busy, formatDateTime, t],
    );

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post(`${base}/api-clients`, { onSuccess: () => form.reset('name') });
    }

    return (
        <Page title={t('API clients')}>
            <div className="space-y-6">
                {plain ? (
                    <Card className="border-amber-200 bg-amber-50">
                        <CardHeader>
                            <CardTitle>{t('Copy this key now')}</CardTitle>
                            <CardDescription>{t('It will not be shown again.')}</CardDescription>
                        </CardHeader>
                        <CardContent>
                            <SecretValue value={plain} />
                        </CardContent>
                    </Card>
                ) : null}

                <Card>
                    <CardHeader>
                        <CardTitle>{t('Create client')}</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <form className="flex flex-col gap-3" onSubmit={submit}>
                            <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
                                <div className="w-full sm:w-56">
                                    <TextField
                                        id="name"
                                        label={t('Name')}
                                        required
                                        value={form.data.name}
                                        onChange={(e) => form.setData('name', e.target.value)}
                                        error={form.errors.name}
                                    />
                                </div>
                                <MultiComboboxField
                                    id="scopes"
                                    className="w-full sm:w-80"
                                    label={t('Scopes')}
                                    creatable
                                    options={scopeOptions}
                                    value={splitList(form.data.scopes)}
                                    onChange={setScopes}
                                    error={form.errors.scopes}
                                />
                                <Button disabled={form.processing}>{t('Create')}</Button>
                            </div>
                            <label className="flex items-center gap-2 text-sm">
                                <input
                                    type="checkbox"
                                    checked={form.data.service}
                                    onChange={(e) => form.setData('service', e.target.checked)}
                                />
                                {t('Service account (no human user; authorized by scopes only)')}
                            </label>
                            <div className="w-full sm:w-80">
                                <AllowedIpsField
                                    value={form.data.allowed_ips}
                                    onChange={(value) => form.setData('allowed_ips', value)}
                                    error={form.errors.allowed_ips}
                                />
                            </div>
                        </form>
                    </CardContent>
                </Card>

                <DataTable columns={columns} data={clients} />
            </div>
            {editingIps ? (
                <AllowedIpsDialog key={editingIps.id} client={editingIps} onClose={() => setEditingIps(null)} />
            ) : null}
        </Page>
    );
}
