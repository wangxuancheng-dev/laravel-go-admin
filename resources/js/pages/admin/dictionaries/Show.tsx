import { Link, router, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Page } from '@/components/page';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';

type Dictionary = { id: number; code: string; name: string; description?: string | null };
type Item = { id: number; label: string; value: string; sort: number; enabled: boolean };

export default function DictionaryShow({ dictionary, items }: { dictionary: Dictionary; items: Item[] }) {
    const t = useT();
    const base = useBase();
    const canManage = useCan()('dictionaries.manage');
    const form = useForm({ label: '', value: '', sort: 0, enabled: true });

    function addItem(event: FormEvent) {
        event.preventDefault();
        form.post(`${base}/dictionaries/${dictionary.id}/items`, {
            onSuccess: () => form.reset('label', 'value'),
        });
    }

    return (
        <Page
            title={dictionary.name}
            actions={
                canManage && (
                    <Button asChild variant="outline">
                        <Link href={`${base}/dictionaries/${dictionary.id}/edit`}>{t('Edit')}</Link>
                    </Button>
                )
            }
        >
            <div className="space-y-6">
                <p className="text-sm text-zinc-600">
                    <span className="font-mono text-xs">{dictionary.code}</span>
                    {dictionary.description ? ` — ${dictionary.description}` : ''}
                </p>

                <Card>
                    <CardHeader>
                        <CardTitle>{t('Items')}</CardTitle>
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
                                {items.map((item) => (
                                    <tr key={item.id} className="border-t border-zinc-100">
                                        <td className="py-2">{item.label}</td>
                                        <td className="py-2 font-mono text-xs">{item.value}</td>
                                        <td className="py-2">{item.sort}</td>
                                        <td className="py-2">{item.enabled ? t('Enabled') : t('Disabled')}</td>
                                        {canManage ? (
                                            <td className="py-2">
                                                <Button
                                                    variant="outline"
                                                    size="sm"
                                                    onClick={() =>
                                                        router.delete(
                                                            `${base}/dictionaries/${dictionary.id}/items/${item.id}`,
                                                        )
                                                    }
                                                >
                                                    {t('Delete')}
                                                </Button>
                                            </td>
                                        ) : null}
                                    </tr>
                                ))}
                            </tbody>
                        </table>

                        {canManage ? (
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
