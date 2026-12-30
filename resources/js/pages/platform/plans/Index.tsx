import { Link, router } from '@inertiajs/react';

import { useConfirm } from '@/components/confirm-dialog';
import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useT } from '@/lib/i18n';
import type { Plan } from '@/types';

type Row = Plan & { tenants: number };

function checkoutBadge(plan: Row, t: (key: string) => string) {
    if (!plan.self_serve) {
        return <span className="text-zinc-500">{t('Assigned by the platform')}</span>;
    }
    const hasStripe = Boolean(plan.stripe_price);
    const hasPay = plan.pay_amount > 0;
    if (hasStripe && hasPay) {
        return <Badge variant="success">{t('On sale')}</Badge>;
    }
    if (hasStripe) {
        return <Badge variant="success">{t('Stripe')}</Badge>;
    }
    if (hasPay) {
        return <Badge variant="success">{t('Payment products')}</Badge>;
    }
    return <Badge variant="outline">{t('Needs a price')}</Badge>;
}

export default function PlansIndex({ plans }: { plans: Row[] }) {
    const t = useT();
    const confirm = useConfirm();

    async function remove(plan: Row) {
        const ok = await confirm({
            title: t('Delete the plan "{name}"?', { name: plan.name }),
            description: t('Its saved features and limits are deleted with it.'),
            confirmLabel: t('Delete'),
            destructive: true,
        });
        if (ok) router.delete(`/platform/plans/${plan.id}`, { preserveScroll: true });
    }

    return (
        <Page
            title={t('Plans')}
            actions={
                <Button asChild>
                    <Link href="/platform/plans/create">{t('New plan')}</Link>
                </Button>
            }
        >
            <Card>
                <CardContent className="overflow-x-auto overscroll-x-contain p-0">
                    <table className="w-full min-w-[40rem] text-sm">
                        <thead>
                            <tr className="text-left text-zinc-500 dark:text-zinc-400">
                                <th className="px-4 py-3">{t('Name')}</th>
                                <th className="px-4 py-3">{t('Slug')}</th>
                                <th className="px-4 py-3">{t('Tenants')}</th>
                                <th className="px-4 py-3">{t('Checkout')}</th>
                                <th className="px-4 py-3" />
                            </tr>
                        </thead>
                        <tbody>
                            {plans.map((plan) => (
                                <tr key={plan.id} className="border-t border-zinc-100 dark:border-zinc-800">
                                    <td className="px-4 py-3">
                                        <Link
                                            href={`/platform/plans/${plan.id}/edit`}
                                            className="font-medium underline-offset-4 hover:underline"
                                        >
                                            {plan.name}
                                        </Link>
                                    </td>
                                    <td className="px-4 py-3 font-mono text-xs">{plan.slug}</td>
                                    <td className="px-4 py-3 tabular-nums">{plan.tenants}</td>
                                    <td className="px-4 py-3">{checkoutBadge(plan, t)}</td>
                                    <td className="px-4 py-3 text-right">
                                        {plan.slug !== 'free' && plan.tenants === 0 ? (
                                            <Button variant="ghost" size="sm" onClick={() => remove(plan)}>
                                                {t('Delete')}
                                            </Button>
                                        ) : null}
                                    </td>
                                </tr>
                            ))}
                            {plans.length === 0 ? (
                                <tr className="border-t border-zinc-100 dark:border-zinc-800">
                                    <td colSpan={5} className="px-4 py-10 text-center text-zinc-500 dark:text-zinc-400">
                                        {t('No plans yet.')}
                                    </td>
                                </tr>
                            ) : null}
                        </tbody>
                    </table>
                </CardContent>
            </Card>
        </Page>
    );
}
