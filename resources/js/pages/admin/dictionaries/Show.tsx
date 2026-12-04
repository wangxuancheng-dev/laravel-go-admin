import { Link, router, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { TextField } from '@/components/form-fields';
import { TrashToggle } from '@/components/trash-toggle';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Page } from '@/components/page';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';

type Dictionary = { id: number; code: string; name: string; description?: string | null };
type Item = { id: number; label: string; value: string; sort: number; enabled: boolean };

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
    const confirm = useConfirm();
    const canManage = useCan()('dictionaries.manage');
    const form = useForm({ label: '', value: '', sort: 0, enabled: true });
    const showPath = `${base}/dictionaries/${dictionary.id}`;

    function addItem(event: FormEvent) {
        event.preventDefault();
        form.post(`${showPath}/items`, {
            onSuccess: () => form.reset('label', 'value'),
        });
    }

    async function removeItem(item: Item) {
        const confirmed = await confirm({
            title: trash
                ? t('Permanently delete "{name}"?', { name: item.label })
                : t('Move "{name}" to trash?', { name: item.label }),
            description: trash ? t("This can't be undone.") : t('You can restore it later from the trash.'),
            confirmLabel: trash ? t('Delete forever') : t('Move to trash'),
            destructive: true,
        });
        if (!confirmed) return;
        router.delete(trash ? `${showPath}/items/${item.id}/force` : `${showPath}/items/${item.id}`, {
            preserveScroll: true,
        });
    }

    async function restoreItem(item: Item) {
        const confirmed = await confirm({
            title: t('Restore "{name}"?', { name: item.label }),
            description: t('It will appear in the list again.'),
            confirmLabel: t('Restore'),
        });
        if (!confirmed) return;
        router.post(`${showPath}/items/${item.id}/restore`, {}, { preserveScroll: true });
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
                <p className="text-sm text-zinc-600">
                    <span className="font-mono text-xs">{dictionary.code}</span>
                    {dictionary.description ? ` — ${dictionary.description}` : ''}
                </p>

                <Card>
                    <CardHeader>
                        <CardTitle>{trash ? t('Trashed items') : t('Items')}</CardTitle>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        <table className="w-full text-sm">
                            <thead>
                                <tr className="text-left text-zinc-500">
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
                                            className="py-8 text-center text-sm text-zinc-500"
                                        >
                                            {trash ? t('Trash is empty.') : t('No items.')}
                                        </td>
                                    </tr>
                                ) : (
                                    items.map((item) => (
                                        <tr key={item.id} className="border-t border-zinc-100">
                                            <td className="py-2">{item.label}</td>
                                            <td className="py-2 font-mono text-xs">{item.value}</td>
                                            <td className="py-2">{item.sort}</td>
                                            <td className="py-2">{item.enabled ? t('Enabled') : t('Disabled')}</td>
                                            {canManage ? (
                                                <td className="py-2">
                                                    <div className="flex gap-2">
                                                        {trash ? (
                                                            <>
                                                                <Button
                                                                    variant="outline"
                                                                    size="sm"
                                                                    onClick={() => restoreItem(item)}
                                                                >
                                                                    {t('Restore')}
                                                                </Button>
                                                                <Button
                                                                    variant="destructive"
                                                                    size="sm"
                                                                    onClick={() => removeItem(item)}
                                                                >
                                                                    {t('Delete forever')}
                                                                </Button>
                                                            </>
                                                        ) : (
                                                            <Button
                                                                variant="outline"
                                                                size="sm"
                                                                onClick={() => removeItem(item)}
                                                            >
                                                                {t('Delete')}
                                                            </Button>
                                                        )}
                                                    </div>
                                                </td>
                                            ) : null}
                                        </tr>
                                    ))
                                )}
                            </tbody>
                        </table>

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
