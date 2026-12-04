import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Page } from '@/components/page';
import { useT } from '@/lib/i18n';

export default function Entitlements({
    matrix,
    plans,
    features,
}: {
    matrix: Record<string, string[]>;
    plans: string[];
    features: string[];
}) {
    const t = useT();
    const form = useForm({ matrix: { ...matrix } });

    function toggle(plan: string, feature: string) {
        const current = new Set(form.data.matrix[plan] ?? []);
        if (current.has(feature)) current.delete(feature);
        else current.add(feature);
        form.setData('matrix', { ...form.data.matrix, [plan]: Array.from(current) });
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put('/platform/entitlements');
    }

    return (
        <Page title={t('Entitlements')}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('Plan features')}</CardTitle>
                    <CardDescription>
                        {t(
                            'Toggle which product features each plan unlocks. Empty DB rows fall back to built-in defaults until you save.',
                        )}
                    </CardDescription>
                </CardHeader>
                <CardContent>
                    <form className="space-y-4" onSubmit={submit}>
                        <div className="overflow-x-auto">
                            <table className="w-full text-sm">
                                <thead>
                                    <tr className="text-left text-zinc-500">
                                        <th className="py-2 pr-4">{t('Feature')}</th>
                                        {plans.map((plan) => (
                                            <th key={plan} className="py-2 pr-4 capitalize">
                                                {plan}
                                            </th>
                                        ))}
                                    </tr>
                                </thead>
                                <tbody>
                                    {features.map((feature) => (
                                        <tr key={feature} className="border-t border-zinc-100">
                                            <td className="py-2 pr-4 font-mono text-xs">{feature}</td>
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
                        <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                    </form>
                </CardContent>
            </Card>
        </Page>
    );
}
