import { Link } from '@inertiajs/react';

import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { useT, useLocale, formatDateTime } from '@/lib/i18n';
import { useTimezone } from '@/lib/timezone';
import { useBase } from '@/lib/utils';

type ExportRow = {
    id: number;
    kind: string;
    status: string;
    rows: number;
    error?: string | null;
    created_at: string;
};

export default function ExportsIndex({ exports: rows }: { exports: ExportRow[] }) {
    const t = useT();
    const base = useBase();
    const locale = useLocale();
    const timezone = useTimezone();

    return (
        <Page title={t('Exports')}>
            <div className="space-y-4">
                <p className="text-sm text-zinc-600">{t('Queued downloads appear here when ready.')}</p>
                <div className="overflow-x-auto rounded-md border border-zinc-200">
                    <table className="w-full text-sm">
                        <thead className="bg-zinc-50 text-left">
                            <tr>
                                <th className="px-3 py-2">{t('Kind')}</th>
                                <th className="px-3 py-2">{t('Status')}</th>
                                <th className="px-3 py-2">{t('Rows')}</th>
                                <th className="px-3 py-2">{t('Created')}</th>
                                <th className="px-3 py-2">{t('Actions')}</th>
                            </tr>
                        </thead>
                        <tbody>
                            {rows.length === 0 ? (
                                <tr>
                                    <td className="px-3 py-4 text-zinc-500" colSpan={5}>
                                        {t('No results.')}
                                    </td>
                                </tr>
                            ) : (
                                rows.map((row) => (
                                    <tr key={row.id} className="border-t border-zinc-100">
                                        <td className="px-3 py-2">{t(row.kind)}</td>
                                        <td className="px-3 py-2">{t(row.status)}</td>
                                        <td className="px-3 py-2">{row.rows}</td>
                                        <td className="px-3 py-2">
                                            {formatDateTime(locale, timezone, row.created_at)}
                                        </td>
                                        <td className="px-3 py-2">
                                            {row.status === 'ready' ? (
                                                <Button asChild variant="outline" size="sm">
                                                    <a href={`${base}/exports/${row.id}/download`}>{t('Download')}</a>
                                                </Button>
                                            ) : null}
                                            {row.error ? <span className="text-red-600">{row.error}</span> : null}
                                        </td>
                                    </tr>
                                ))
                            )}
                        </tbody>
                    </table>
                </div>
                <Button asChild variant="outline">
                    <Link href={`${base}/operation-logs`}>{t('Operation logs')}</Link>
                </Button>
            </div>
        </Page>
    );
}
