import { useForm } from '@inertiajs/react';
import { useMemo, type FormEvent } from 'react';

import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';

type Tenant = { id: number; code: string; name: string };

type ProductRow = {
    id: number;
    name: string;
    provider: string;
    direction: string;
    currency: string;
    granted: boolean;
};

export default function TenantGrants({ tenant, products }: { tenant: Tenant; products: ProductRow[] }) {
    const t = useT();
    const base = useBase();
    const form = useForm({
        product_ids: products.filter((p) => p.granted).map((p) => p.id),
    });
    useUnsavedChanges(form.isDirty && !form.processing);

    const granted = useMemo(() => new Set(form.data.product_ids), [form.data.product_ids]);

    function toggle(id: number) {
        const next = new Set(granted);
        if (next.has(id)) next.delete(id);
        else next.add(id);
        form.setData('product_ids', Array.from(next));
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put(`${base}/payments/tenants/${tenant.id}/products`, { onSuccess: () => form.setDefaults() });
    }

    return (
        <Page title={t('Tenant payment products')}>
            <p className="mb-4 text-sm text-zinc-600 dark:text-zinc-400">
                {tenant.name}{' '}
                <span className="font-mono text-xs text-zinc-500 dark:text-zinc-400">({tenant.code})</span>
            </p>
            <form className="space-y-4" onSubmit={submit}>
                <Card>
                    <CardContent className="p-0">
                        {products.length === 0 ? (
                            <p className="p-6 text-sm text-zinc-500 dark:text-zinc-400">
                                {t('No platform payment products.')}
                            </p>
                        ) : (
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead className="w-12">{t('Grant')}</TableHead>
                                        <TableHead>{t('Name')}</TableHead>
                                        <TableHead>{t('Provider')}</TableHead>
                                        <TableHead>{t('Direction')}</TableHead>
                                        <TableHead>{t('Currency')}</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {products.map((row) => (
                                        <TableRow key={row.id}>
                                            <TableCell>
                                                <Checkbox
                                                    checked={granted.has(row.id)}
                                                    onCheckedChange={() => toggle(row.id)}
                                                    aria-label={row.name}
                                                />
                                            </TableCell>
                                            <TableCell className="font-medium">{row.name}</TableCell>
                                            <TableCell>
                                                <span className="font-mono text-xs">{row.provider}</span>
                                            </TableCell>
                                            <TableCell>
                                                <Badge variant="secondary">
                                                    {row.direction === 'payout' ? t('Payout') : t('Collect')}
                                                </Badge>
                                            </TableCell>
                                            <TableCell>{row.currency}</TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        )}
                    </CardContent>
                </Card>
                {products.length > 0 ? (
                    <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                ) : null}
            </form>
        </Page>
    );
}
