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

type Webhook = {
    id: number;
    url: string;
    events: string;
    active: boolean;
    created_at: string;
};

const columnHelper = createColumnHelper<Webhook>();

export default function WebhooksIndex({ webhooks, secret }: { webhooks: Webhook[]; secret?: string | null }) {
    const t = useT();
    const base = useBase();
    const formatDateTime = useFormatDateTime();
    const form = useForm({ url: '', events: '*' });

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
                    <Button
                        size="sm"
                        variant="outline"
                        onClick={() => router.delete(`${base}/webhooks/${row.original.id}`)}
                    >
                        {t('Delete')}
                    </Button>
                ),
            }),
        ],
        [base, formatDateTime, t],
    );

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post(`${base}/webhooks`, { onSuccess: () => form.reset() });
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
                            <p className="break-all font-mono text-sm">{secret}</p>
                        </CardContent>
                    </Card>
                ) : null}

                <Card>
                    <CardHeader>
                        <CardTitle>{t('Add webhook')}</CardTitle>
                        <CardDescription>
                            {t('Events are comma-separated names such as article.created,task.updated, or * for all.')}
                        </CardDescription>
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
                            <TextField
                                id="events"
                                label={t('Events')}
                                value={form.data.events}
                                onChange={(e) => form.setData('events', e.target.value)}
                                error={form.errors.events}
                            />
                            <Button disabled={form.processing}>{t('Create')}</Button>
                        </form>
                    </CardContent>
                </Card>

                <DataTable columns={columns} data={webhooks} />
            </div>
        </Page>
    );
}
