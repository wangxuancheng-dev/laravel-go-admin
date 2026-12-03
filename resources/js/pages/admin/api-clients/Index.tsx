import { router, useForm } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, type FormEvent } from 'react';

import { DataTable } from '@/components/data-table';
import { TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';

type Client = {
    id: number;
    name: string;
    scopes: string;
    last_used_at: string | null;
    created_at: string;
};

const columnHelper = createColumnHelper<Client>();

export default function ApiClientsIndex({ clients, plain }: { clients: Client[]; plain?: string | null }) {
    const t = useT();
    const base = useBase();
    const formatDateTime = useFormatDateTime();
    const form = useForm({ name: '', scopes: '*' });

    const columns = useMemo(
        () => [
            columnHelper.accessor('name', { header: t('Name') }),
            columnHelper.accessor('scopes', { header: t('Scopes') }),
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
                    <Button
                        size="sm"
                        variant="outline"
                        onClick={() => router.delete(`${base}/api-clients/${row.original.id}`)}
                    >
                        {t('Revoke')}
                    </Button>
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
                            {t(
                                'Scopes are comma-separated permission slugs, or * for all permissions the owner holds.',
                            )}
                        </CardDescription>
                    </CardHeader>
                    <CardContent>
                        <form className="flex flex-col gap-3 sm:flex-row sm:items-end" onSubmit={submit}>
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
                        </form>
                    </CardContent>
                </Card>

                <DataTable columns={columns} data={clients} />
            </div>
        </Page>
    );
}
