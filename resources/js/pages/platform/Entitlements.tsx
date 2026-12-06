import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Page } from '@/components/page';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';

type Quota = { per_minute: number; per_day: number; storage_mb: number };

export default function Entitlements({
    matrix,
    quotas,
    plans,
    features,
}: {
    matrix: Record<string, string[]>;
    quotas: Record<string, Quota>;
    plans: string[];
    features: string[];
}) {
    const t = useT();
    const confirm = useConfirm();
    const form = useForm({
        matrix: { ...matrix },
        quotas: Object.fromEntries(
            plans.map((plan) => [plan, { ...(quotas[plan] ?? { per_minute: 60, per_day: 5000, storage_mb: 1024 }) }]),
        ),
    });
    useUnsavedChanges(form.isDirty && !form.processing);

    function toggle(plan: string, feature: string) {
        const current = new Set(form.data.matrix[plan] ?? []);
        if (current.has(feature)) current.delete(feature);
        else current.add(feature);
        form.setData('matrix', {
            ...form.data.matrix,
            [plan]: Array.from(current),
        });
    }

    function setQuota(plan: string, field: keyof Quota, value: number) {
        form.setData('quotas', {
            ...form.data.quotas,
            [plan]: { ...form.data.quotas[plan], [field]: value },
        });
    }

    async function submit(event: FormEvent) {
        event.preventDefault();
        const ok = await confirm({
            title: t('Save entitlements for every plan?'),
            description: t('Every tenant on an affected plan gains or loses these features and quotas right away.'),
            confirmLabel: t('Save'),
        });
        if (ok)
            form.put('/platform/entitlements', {
                onSuccess: () => form.setDefaults(),
            });
    }

    return (
        <Page title={t('Entitlements')}>
            <form className="space-y-6" onSubmit={submit}>
                <Card>
                    <CardHeader>
                        <CardTitle>{t('Plan features')}</CardTitle>
                        <CardDescription>
                            {t('Empty DB rows fall back to built-in defaults until you save.')}
                        </CardDescription>
                    </CardHeader>
                    <CardContent>
                        <div className="overflow-x-auto overscroll-x-contain">
                            <table className="w-full min-w-[36rem] text-sm">
                                <thead>
                                    <tr className="text-left text-zinc-500 dark:text-zinc-400">
                                        <th className="py-2 pr-4">{t('Feature')}</th>
                                        {plans.map((plan) => (
                                            <th key={plan} className="py-2 pr-4 capitalize">
                                                {t(plan)}
                                            </th>
                                        ))}
                                    </tr>
                                </thead>
                                <tbody>
                                    {features.map((feature) => (
                                        <tr key={feature} className="border-t border-zinc-100 dark:border-zinc-800">
                                            <td className="py-2 pr-4 font-mono text-xs">{t(feature)}</td>
                                            {plans.map((plan) => (
                                                <td key={plan} className="py-2 pr-4">
                                                    <input
                                                        type="checkbox"
                                                        checked={(form.data.matrix[plan] ?? []).includes(feature)}
                                                        onChange={() => toggle(plan, feature)}
                                                    />
                                                </td>
                                            ))}
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </div>
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle>{t('API quotas')}</CardTitle>
                        <CardDescription>{t('Use 0 for unlimited daily requests or storage.')}</CardDescription>
                    </CardHeader>
                    <CardContent>
                        <div className="overflow-x-auto overscroll-x-contain">
                            <table className="w-full min-w-[28rem] text-sm">
                                <thead>
                                    <tr className="text-left text-zinc-500 dark:text-zinc-400">
                                        <th className="py-2 pr-4">{t('Plan')}</th>
                                        <th className="py-2 pr-4">{t('Per minute')}</th>
                                        <th className="py-2 pr-4">{t('Per day')}</th>
                                        <th className="py-2 pr-4">{t('Media storage (MB)')}</th>
                                    </tr>
                                </thead>
                                <tbody>
                                    {plans.map((plan) => (
                                        <tr key={plan} className="border-t border-zinc-100 dark:border-zinc-800">
                                            <td className="py-2 pr-4 capitalize">{t(plan)}</td>
                                            <td className="py-2 pr-4">
                                                <Input
                                                    type="number"
                                                    className="w-full max-w-28"
                                                    value={form.data.quotas[plan]?.per_minute ?? 0}
                                                    onChange={(e) =>
                                                        setQuota(plan, 'per_minute', Number(e.target.value) || 0)
                                                    }
                                                />
                                            </td>
                                            <td className="py-2 pr-4">
                                                <Input
                                                    type="number"
                                                    className="w-full max-w-36"
                                                    value={form.data.quotas[plan]?.per_day ?? 0}
                                                    onChange={(e) =>
                                                        setQuota(plan, 'per_day', Number(e.target.value) || 0)
                                                    }
                                                />
                                            </td>
                                            <td className="py-2 pr-4">
                                                <Input
                                                    type="number"
                                                    min={0}
                                                    className="w-full max-w-36"
                                                    value={form.data.quotas[plan]?.storage_mb ?? 0}
                                                    onChange={(e) =>
                                                        setQuota(plan, 'storage_mb', Number(e.target.value) || 0)
                                                    }
                                                />
                                            </td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </div>
                    </CardContent>
                </Card>

                <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
            </form>
        </Page>
    );
}
