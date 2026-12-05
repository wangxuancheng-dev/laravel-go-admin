import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { TextField } from '@/components/form-fields';
import { RecordActions } from '@/components/record-actions';
import { TrashToggle } from '@/components/trash-toggle';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Page } from '@/components/page';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';

type Dictionary = {
    id: number;
    code: string;
    name: string;
    description?: string | null;
};
type Item = {
    id: number;
    label: string;
    value: string;
    sort: number;
    enabled: boolean;
};

export default function DictionaryShow({
    dictionary,
    items,
    trash = false,
}: {
    dictionary: Dictionary;
    items: Item[];
    trash?: boolean;
}) {
    const t = useT();
    const base = useBase();
    const canManage = useCan()('dictionaries.manage');
    const form = useForm({ label: '', value: '', sort: 0, enabled: true });
    const showPath = `${base}/dictionaries/${dictionary.id}`;

    function addItem(event: FormEvent) {
        event.preventDefault();
        form.post(`${showPath}/items`, {
            onSuccess: () => form.reset('label', 'value'),
        });
    }

    return (
        <Page
            title={dictionary.name}
            actions={
                <div className="flex gap-2">
                    {canManage && <TrashToggle href={showPath} trash={trash} />}
                    {canManage && !trash && (
                        <Button asChild variant="outline">
                            <Link href={`${showPath}/edit`}>{t('Edit')}</Link>
                        </Button>
                    )}
                </div>
            }
        >
            <div className="space-y-6">
                <p className="text-sm text-zinc-600 dark:text-zinc-400">
                    <span className="font-mono text-xs">{dictionary.code}</span>
                    {dictionary.description ? ` — ${dictionary.description}` : ''}
                </p>

                <Card>
                    <CardHeader>
                        <CardTitle>{trash ? t('Trashed items') : t('Items')}</CardTitle>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        <div className="overflow-x-auto">
                            <table className="w-full min-w-[32rem] text-sm">
                                <thead>
                                    <tr className="text-left text-zinc-500 dark:text-zinc-400">
                                        <th className="py-1">{t('Label')}</th>
                                        <th className="py-1">{t('Value')}</th>
                                        <th className="py-1">{t('Sort')}</th>
                                        <th className="py-1">{t('Status')}</th>
                                        {canManage ? <th className="py-1">{t('Actions')}</th> : null}
                                    </tr>
                                </thead>
                                <tbody>
                                    {items.length === 0 ? (
                                        <tr>
                                            <td
                                                colSpan={canManage ? 5 : 4}
                                                className="py-8 text-center text-sm text-zinc-500 dark:text-zinc-400"
                                            >
                                                {trash ? t('Trash is empty.') : t('No items.')}
                                            </td>
                                        </tr>
                                    ) : (
                                        items.map((item) => (
                                            <tr key={item.id} className="border-t border-zinc-100 dark:border-zinc-800">
                                                <td className="py-2">{item.label}</td>
                                                <td className="max-w-[12rem] truncate py-2 font-mono text-xs">
                                                    {item.value}
                                                </td>
                                                <td className="py-2">{item.sort}</td>
                                                <td className="py-2">{item.enabled ? t('Enabled') : t('Disabled')}</td>
                                                {canManage ? (
                                                    <td className="py-2">
                                                        <RecordActions
                                                            href={`${showPath}/items/${item.id}`}
                                                            name={item.label}
                                                            canEdit={false}
                                                            canDelete
                                                            trash={trash}
                                                        />
                                                    </td>
                                                ) : null}
                                            </tr>
                                        ))
                                    )}
                                </tbody>
                            </table>
                        </div>

                        {canManage && !trash ? (
                            <form className="grid max-w-2xl gap-3 sm:grid-cols-4" onSubmit={addItem}>
                                <TextField
                                    id="label"
                                    label={t('Label')}
                                    required
                                    value={form.data.label}
                                    onChange={(e) => form.setData('label', e.target.value)}
                                    error={form.errors.label}
                                />
                                <TextField
                                    id="value"
                                    label={t('Value')}
                                    required
                                    value={form.data.value}
                                    onChange={(e) => form.setData('value', e.target.value)}
                                    error={form.errors.value}
                                />
                                <TextField
                                    id="sort"
                                    label={t('Sort')}
                                    type="number"
                                    value={String(form.data.sort)}
                                    onChange={(e) => form.setData('sort', Number(e.target.value) || 0)}
                                />
                                <div className="flex items-end">
                                    <Button disabled={form.processing}>{t('Add item')}</Button>
                                </div>
                            </form>
                        ) : null}
                    </CardContent>
                </Card>
            </div>
        </Page>
    );
}
