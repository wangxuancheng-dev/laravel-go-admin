import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Page } from '@/components/page';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';

type Feature = { slug: string; name: string; available: boolean };
type Limit = { slug: string; name: string; unit: string; min: number };

export default function Entitlements({
    matrix,
    quotas,
    plans,
    features,
    limits,
}: {
    matrix: Record<string, string[]>;
    quotas: Record<string, Record<string, number>>;
    plans: string[];
    features: Feature[];
    limits: Limit[];
}) {
    const t = useT();
    const confirm = useConfirm();
    const form = useForm({
        matrix: { ...matrix },
        quotas: Object.fromEntries(plans.map((plan) => [plan, { ...quotas[plan] }])),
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

    function setQuota(plan: string, field: string, value: number) {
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
                                        <tr
                                            key={feature.slug}
                                            className="border-t border-zinc-100 dark:border-zinc-800"
                                        >
                                            <td className="py-2 pr-4">
                                                <span className={feature.available ? undefined : 'text-zinc-400'}>
                                                    {t(feature.name)}
                                                </span>
                                                {feature.available ? null : (
                                                    <span className="ml-2 text-xs text-zinc-500 dark:text-zinc-400">
                                                        {t('Off on this system')}
                                                    </span>
                                                )}
                                            </td>
                                            {plans.map((plan) => (
                                                <td key={plan} className="py-2 pr-4">
                                                    <input
                                                        type="checkbox"
                                                        aria-label={`${t(feature.name)} · ${t(plan)}`}
                                                        disabled={!feature.available}
                                                        checked={(form.data.matrix[plan] ?? []).includes(feature.slug)}
                                                        onChange={() => toggle(plan, feature.slug)}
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
                        <CardTitle>{t('Plan limits')}</CardTitle>
                        <CardDescription>{t('Use 0 for no limit.')}</CardDescription>
                    </CardHeader>
                    <CardContent>
                        <div className="overflow-x-auto overscroll-x-contain">
                            <table className="w-full min-w-[36rem] text-sm">
                                <thead>
                                    <tr className="text-left text-zinc-500 dark:text-zinc-400">
                                        <th className="py-2 pr-4">{t('Limit')}</th>
                                        {plans.map((plan) => (
                                            <th key={plan} className="py-2 pr-4 capitalize">
                                                {t(plan)}
                                            </th>
                                        ))}
                                    </tr>
                                </thead>
                                <tbody>
                                    {limits.map(({ slug: key, name, unit, min }) => (
                                        <tr key={key} className="border-t border-zinc-100 dark:border-zinc-800">
                                            <td className="py-2 pr-4">
                                                {t(name)}
                                                {unit ? <span className="text-zinc-500"> ({t(unit)})</span> : null}
                                                {min > 0 ? (
                                                    <span className="ml-2 text-xs text-zinc-500 dark:text-zinc-400">
                                                        {t('at least {min}', { min })}
                                                    </span>
                                                ) : null}
                                            </td>
                                            {plans.map((plan) => (
                                                <td key={plan} className="py-2 pr-4">
                                                    <Input
                                                        type="number"
                                                        min={0}
                                                        aria-label={`${t(name)} · ${t(plan)}`}
                                                        className="w-full max-w-32"
                                                        value={form.data.quotas[plan]?.[key] ?? 0}
                                                        onChange={(e) =>
                                                            setQuota(plan, key, Number(e.target.value) || 0)
                                                        }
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

                <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
            </form>
        </Page>
    );
}
