import { router, useForm } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, type FormEvent } from 'react';

import { DataTable } from '@/components/data-table';
import { TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';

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
    const form = useForm({ name: '', scopes: '*', service: false });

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
                        <Button
                            size="sm"
                            variant="outline"
                            onClick={() => router.post(`${base}/api-clients/${row.original.id}/rotate`)}
                        >
                            {t('Rotate key')}
                        </Button>
                        <Button
                            size="sm"
                            variant="outline"
                            onClick={() => router.delete(`${base}/api-clients/${row.original.id}`)}
                        >
                            {t('Revoke')}
                        </Button>
                    </div>
                ),
            }),
        ],
        [base, formatDateTime, t],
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
                            <p className="break-all font-mono text-sm">{plain}</p>
                        </CardContent>
                    </Card>
                ) : null}

                <Card>
                    <CardHeader>
                        <CardTitle>{t('Create client')}</CardTitle>
                        <CardDescription>
                            {t('Scopes are public API scopes (see docs), permission slugs, or * for unrestricted.')}
                            {scopes.length > 0 ? ` ${scopes.join(', ')}` : ''}
                        </CardDescription>
                    </CardHeader>
                    <CardContent>
                        <form className="flex flex-col gap-3" onSubmit={submit}>
                            <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
                                <TextField
                                    id="name"
                                    label={t('Name')}
                                    required
                                    value={form.data.name}
                                    onChange={(e) => form.setData('name', e.target.value)}
                                    error={form.errors.name}
                                />
                                <TextField
                                    id="scopes"
                                    label={t('Scopes')}
                                    value={form.data.scopes}
                                    onChange={(e) => form.setData('scopes', e.target.value)}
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
                        </form>
                    </CardContent>
                </Card>

                <DataTable columns={columns} data={clients} />
            </div>
        </Page>
    );
}
