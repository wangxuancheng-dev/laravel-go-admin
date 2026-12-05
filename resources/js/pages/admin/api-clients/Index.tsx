import { router, useForm } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, type FormEvent } from 'react';

import { MultiCombobox, splitList } from '@/components/combobox';
import { useConfirm } from '@/components/confirm-dialog';
import { SecretValue } from '@/components/copy-button';
import { DataTable } from '@/components/data-table';
import { FieldError, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Label } from '@/components/ui/label';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

type Client = {
    id: number;
    name: string;
    scopes: string;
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
    const confirm = useConfirm();
    const { busy, confirmThen } = useVisitLock();
    const form = useForm({ name: '', scopes: '*', service: false });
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
            () =>
                confirm({
                    title: t('Rotate the key for "{name}"?', { name: client.name }),
                    description: t('The current key stops working immediately. Integrations using it must be updated.'),
                    confirmLabel: t('Rotate key'),
                    destructive: true,
                }),
            (opts) => router.post(`${base}/api-clients/${client.id}/rotate`, {}, opts),
        );
    }

    async function revoke(client: Client) {
        await confirmThen(
            () =>
                confirm({
                    title: t('Revoke "{name}"?', { name: client.name }),
                    description: t("Requests with this key are rejected immediately. This can't be undone."),
                    confirmLabel: t('Revoke'),
                    destructive: true,
                }),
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
                                <div className="min-w-0 flex-1">
                                    <TextField
                                        id="name"
                                        label={t('Name')}
                                        required
                                        value={form.data.name}
                                        onChange={(e) => form.setData('name', e.target.value)}
                                        error={form.errors.name}
                                    />
                                </div>
                                <div className="min-w-0 flex-1 space-y-2">
                                    <Label htmlFor="scopes">{t('Scopes')}</Label>
                                    <MultiCombobox
                                        id="scopes"
                                        creatable
                                        options={scopeOptions}
                                        value={splitList(form.data.scopes)}
                                        onChange={setScopes}
                                        invalid={Boolean(form.errors.scopes)}
                                    />
                                    <FieldError message={form.errors.scopes} />
                                </div>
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
                        </form>
                    </CardContent>
                </Card>

                <DataTable columns={columns} data={clients} />
            </div>
        </Page>
    );
}
