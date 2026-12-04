import { useForm } from '@inertiajs/react';
import { useRef, type FormEvent } from 'react';

import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Page } from '@/components/page';
import { useT, useLocale, formatDateTime } from '@/lib/i18n';
import { useTimezone } from '@/lib/timezone';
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

export default function ImportsIndex({ imports: rows }: { imports: ImportRow[] }) {
    const t = useT();
    const base = useBase();
    const locale = useLocale();
    const timezone = useTimezone();
    const form = useForm<{ file: File | null }>({ file: null });
    const fileRef = useRef<HTMLInputElement>(null);

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post(`${base}/imports/users`, { forceFormData: true });
    }

    return (
        <Page title={t('Imports')}>
            <div className="space-y-6">
                <Card>
                    <CardHeader>
                        <CardTitle>{t('Import users')}</CardTitle>
                        <CardDescription>
                            {t(
                                'CSV with columns name,email,password. Users with a blank password set one via "Forgot password".',
                            )}
                        </CardDescription>
                    </CardHeader>
                    <CardContent>
                        <form className="space-y-3" onSubmit={submit}>
                            <input
                                ref={fileRef}
                                type="file"
                                accept=".csv,text/csv"
                                className="hidden"
                                onChange={(e) => form.setData('file', e.target.files?.[0] ?? null)}
                            />
                            <div className="flex flex-wrap items-center gap-3">
                                <Button
                                    type="button"
                                    variant="outline"
                                    disabled={form.processing}
                                    onClick={() => fileRef.current?.click()}
                                >
                                    {t('Choose CSV')}
                                </Button>
                                <span className="min-w-0 truncate text-sm text-zinc-600">
                                    {form.data.file?.name ?? t('No file selected')}
                                </span>
                                <Button disabled={form.processing || !form.data.file}>
                                    {form.processing ? t('Uploading...') : t('Queue import')}
                                </Button>
                            </div>
                            {form.errors.file ? <p className="text-sm text-red-600">{form.errors.file}</p> : null}
                        </form>
                    </CardContent>
                </Card>

                <div className="overflow-x-auto rounded-md border border-zinc-200">
                    <table className="w-full text-sm">
                        <thead className="bg-zinc-50 text-left">
                            <tr>
                                <th className="px-3 py-2">{t('Kind')}</th>
                                <th className="px-3 py-2">{t('Status')}</th>
                                <th className="px-3 py-2">{t('Rows')}</th>
                                <th className="px-3 py-2">{t('Failed')}</th>
                                <th className="px-3 py-2">{t('Created')}</th>
                                <th className="px-3 py-2">{t('Actions')}</th>
                            </tr>
                        </thead>
                        <tbody>
                            {rows.length === 0 ? (
                                <tr>
                                    <td className="px-3 py-4 text-zinc-500" colSpan={6}>
                                        {t('No imports yet.')}
                                    </td>
                                </tr>
                            ) : (
                                rows.map((row) => {
                                    const failed = row.status === 'failed' || row.failed > 0;
                                    return (
                                        <tr key={row.id} className="border-t border-zinc-100 align-top">
                                            <td className="px-3 py-2">{t(row.kind)}</td>
                                            <td className="px-3 py-2">
                                                <Badge
                                                    variant={row.status === 'ready' ? 'success' : 'secondary'}
                                                    className={
                                                        row.status === 'failed'
                                                            ? 'border-transparent bg-red-100 text-red-800'
                                                            : undefined
                                                    }
                                                >
                                                    {t(row.status)}
                                                </Badge>
                                            </td>
                                            <td className="px-3 py-2">{row.rows}</td>
                                            <td
                                                className={`px-3 py-2 ${row.failed > 0 ? 'font-medium text-red-700' : ''}`}
                                            >
                                                {row.failed}
                                            </td>
                                            <td className="px-3 py-2">
                                                {formatDateTime(locale, timezone, row.created_at)}
                                            </td>
                                            <td className="px-3 py-2">
                                                <div className="flex max-w-md flex-col gap-2">
                                                    {row.error ? (
                                                        <p className="text-sm text-red-700">{row.error}</p>
                                                    ) : null}
                                                    {failed && !row.error && row.error_path ? (
                                                        <p className="text-sm text-amber-700">
                                                            {t('Some rows failed. Download the error CSV for details.')}
                                                        </p>
                                                    ) : null}
                                                    <div className="flex flex-wrap gap-2">
                                                        {row.path ? (
                                                            <Button asChild variant="outline" size="sm">
                                                                <a href={`${base}/imports/${row.id}/download`}>
                                                                    {t('Source CSV')}
                                                                </a>
                                                            </Button>
                                                        ) : null}
                                                        {row.error_path ? (
                                                            <Button asChild variant="outline" size="sm">
                                                                <a
                                                                    href={`${base}/imports/${row.id}/download?file=errors`}
                                                                >
                                                                    {t('Error CSV')}
                                                                </a>
                                                            </Button>
                                                        ) : null}
                                                    </div>
                                                </div>
                                            </td>
                                        </tr>
                                    );
                                })
                            )}
                        </tbody>
                    </table>
                </div>
            </div>
        </Page>
    );
}
