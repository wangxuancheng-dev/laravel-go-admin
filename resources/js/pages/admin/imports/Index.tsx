import { useForm, usePoll } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useEffect, useMemo, useState, type FormEvent } from 'react';

import { DataTable } from '@/components/data-table';
import { FileField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';

type ImportRow = {
    id: number;
    kind: string;
    status: string;
    rows: number;
    failed: number;
    path?: string | null;
    error?: string | null;
    error_path?: string | null;
    created_at: string;
};

const column = createColumnHelper<ImportRow>();

function statusVariant(status: string): 'success' | 'secondary' | 'outline' {
    if (status === 'ready') return 'success';
    if (status === 'failed') return 'outline';
    return 'secondary';
}

export default function ImportsIndex({ imports: rows }: { imports: ImportRow[] }) {
    const t = useT();
    const base = useBase();
    const formatDateTime = useFormatDateTime();
    const form = useForm<{ file: File | null }>({ file: null });
    const [fileName, setFileName] = useState<string | null>(null);
    const busy = rows.some((row) => row.status === 'queued' || row.status === 'running');
    const poll = usePoll(3000, { only: ['imports'] }, { autoStart: false });

    useEffect(() => {
        if (busy) poll.start();
        else poll.stop();
        return poll.stop;
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [busy]);

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post(`${base}/imports/users`, {
            forceFormData: true,
            onSuccess: () => {
                form.reset();
                setFileName(null);
            },
        });
    }

    const columns = useMemo(
        () => [
            column.accessor('kind', {
                header: t('Kind'),
                cell: (info) => t(info.getValue()),
            }),
            column.accessor('status', {
                header: t('Status'),
                cell: (info) => {
                    const status = info.getValue();
                    return (
                        <Badge
                            variant={statusVariant(status)}
                            className={status === 'failed' ? 'border-transparent bg-red-100 text-red-800' : undefined}
                        >
                            {t(status)}
                        </Badge>
                    );
                },
            }),
            column.accessor('rows', { header: t('Rows') }),
            column.accessor('failed', {
                header: t('Failed'),
                cell: (info) => (
                    <span className={info.getValue() > 0 ? 'font-medium text-red-700' : undefined}>
                        {info.getValue()}
                    </span>
                ),
            }),
            column.accessor('created_at', {
                header: t('Created'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            column.display({
                id: 'actions',
                header: t('Actions'),
                cell: ({ row }) => {
                    const failed = row.original.status === 'failed' || row.original.failed > 0;
                    return (
                        <div className="flex max-w-md flex-col gap-2 break-words">
                            {row.original.error ? (
                                <p className="text-sm break-words text-red-700">{row.original.error}</p>
                            ) : null}
                            {failed && !row.original.error && row.original.error_path ? (
                                <p className="text-sm break-words text-amber-700">
                                    {t('Some rows failed. Download the error CSV for details.')}
                                </p>
                            ) : null}
                            <div className="flex flex-wrap gap-2">
                                {row.original.path ? (
                                    <Button asChild variant="outline" size="sm">
                                        <a href={`${base}/imports/${row.original.id}/download`}>{t('Source CSV')}</a>
                                    </Button>
                                ) : null}
                                {row.original.error_path ? (
                                    <Button asChild variant="outline" size="sm">
                                        <a href={`${base}/imports/${row.original.id}/download?file=errors`}>
                                            {t('Error CSV')}
                                        </a>
                                    </Button>
                                ) : null}
                            </div>
                        </div>
                    );
                },
            }),
        ],
        [base, formatDateTime, t],
    );

    return (
        <Page title={t('Imports')}>
            <div className="space-y-6">
                <Card>
                    <CardHeader>
                        <CardTitle>{t('Import users')}</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <form className="max-w-xl space-y-3" onSubmit={submit}>
                            <p className="text-sm text-zinc-500 dark:text-zinc-400">
                                {t(
                                    'CSV with columns name,email,password. Users with a blank password set one via "Forgot password".',
                                )}
                            </p>
                            <FileField
                                id="file"
                                label={t('File')}
                                accept=".csv,text/csv"
                                disabled={form.processing}
                                buttonLabel={t('Choose CSV')}
                                fileName={fileName}
                                onChange={(files) => {
                                    const file = files?.[0] ?? null;
                                    form.setData('file', file);
                                    setFileName(file?.name ?? null);
                                }}
                                error={form.errors.file}
                            />
                            <Button disabled={form.processing || !form.data.file}>
                                {form.processing ? t('Uploading...') : t('Queue import')}
                            </Button>
                        </form>
                    </CardContent>
                </Card>

                <DataTable columns={columns} data={rows} empty={t('No imports yet.')} />
            </div>
        </Page>
    );
}
