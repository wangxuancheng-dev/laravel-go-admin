import { useForm } from '@inertiajs/react';
import { useMemo, type FormEvent } from 'react';

import { Page } from '@/components/page';
import { PaymentsNav } from '@/components/payments-nav';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Switch } from '@/components/ui/switch';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';

type Offering = {
    source: string;
    source_id: number;
    name: string;
    direction: string;
    currency: string;
    provider: string;
    enabled: boolean;
};

export default function OfferingsIndex({ offerings = [] }: { offerings?: Offering[] }) {
    const t = useT();
    const base = useBase();
    const canManage = useCan()('payments.manage');
    const form = useForm({
        items: offerings.map((o) => ({
            source: o.source,
            source_id: o.source_id,
            name: o.name,
            enabled: o.enabled,
        })),
    });
    useUnsavedChanges(form.isDirty && !form.processing);

    const keys = useMemo(() => offerings.map((o) => `${o.source}:${o.source_id}`), [offerings]);

    function setItem(index: number, patch: Partial<Offering>) {
        const next = form.data.items.map((item, i) => (i === index ? { ...item, ...patch } : item));
        form.setData('items', next);
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!canManage) return;
        form.put(`${base}/payments/offerings`, { onSuccess: () => form.setDefaults() });
    }

    return (
        <Page title={t('C-end payment methods')}>
            <PaymentsNav active="offerings" />
            <form className="space-y-4" onSubmit={submit}>
                <Card>
                    <CardContent className="p-0">
                        {offerings.length === 0 ? (
                            <p className="p-6 text-sm text-zinc-500 dark:text-zinc-400">
                                {t('No C-end payment methods.')}
                            </p>
                        ) : (
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>{t('Name')}</TableHead>
                                        <TableHead>{t('Offering source')}</TableHead>
                                        <TableHead>{t('Direction')}</TableHead>
                                        <TableHead>{t('Currency')}</TableHead>
                                        <TableHead>{t('Provider')}</TableHead>
                                        <TableHead className="w-24">{t('Enabled')}</TableHead>
                                        <TableHead>{t('Display name')}</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {offerings.map((row, index) => (
                                        <TableRow key={keys[index]}>
                                            <TableCell className="font-medium">{row.name}</TableCell>
                                            <TableCell>
                                                <Badge variant="secondary">
                                                    {row.source === 'platform' ? t('Platform') : t('Local')}
                                                </Badge>
                                            </TableCell>
                                            <TableCell>
                                                {row.direction === 'payout' ? t('Payout') : t('Collect')}
                                            </TableCell>
                                            <TableCell>{row.currency}</TableCell>
                                            <TableCell>
                                                <span className="font-mono text-xs">{row.provider}</span>
                                            </TableCell>
                                            <TableCell>
                                                <Switch
                                                    checked={form.data.items[index]?.enabled ?? false}
                                                    onCheckedChange={(checked) => setItem(index, { enabled: checked })}
                                                    disabled={!canManage}
                                                    aria-label={t('Enabled')}
                                                />
                                            </TableCell>
                                            <TableCell>
                                                <Input
                                                    id={`name-${keys[index]}`}
                                                    value={form.data.items[index]?.name ?? ''}
                                                    onChange={(e) => setItem(index, { name: e.target.value })}
                                                    disabled={!canManage}
                                                />
                                            </TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        )}
                    </CardContent>
                </Card>
                {offerings.length > 0 && canManage ? (
                    <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                ) : null}
            </form>
        </Page>
    );
}
