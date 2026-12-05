import { router, useForm } from '@inertiajs/react';

import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

type Props = {
    plan: string;
    plans: string[];
    tenant_managed: boolean;
    stripe_enabled: boolean;
    stripe_customer: string | null;
};

const paidPlans = ['pro', 'enterprise'];

export default function BillingIndex({ plan, plans, tenant_managed, stripe_enabled, stripe_customer }: Props) {
    const t = useT();
    const base = useBase();
    const canManage = useCan()('billing.manage');
    const checkout = useForm({ plan: 'pro' });
    const { busy, run } = useVisitLock();

    function startCheckout(target: string) {
        if (checkout.processing) return;
        checkout.setData('plan', target);
        checkout.post(`${base}/billing/checkout`, { preserveScroll: true });
    }

    return (
        <Page title={t('Billing')}>
            <div className="space-y-4">
                <Card>
                    <CardHeader>
                        <CardTitle>{t('Current plan')}</CardTitle>
                        {!tenant_managed ? <CardDescription>{t('Plans are platform-managed.')}</CardDescription> : null}
                    </CardHeader>
                    <CardContent className="space-y-4">
                        <div className="flex items-center gap-2">
                            <Badge variant="secondary">{t(plan)}</Badge>
                            {!tenant_managed && (
                                <span className="text-sm text-zinc-500 dark:text-zinc-400">
                                    {t('Connect a tenant to subscribe via Stripe.')}
                                </span>
                            )}
                        </div>
                        {!tenant_managed && (
                            <ul className="list-inside list-disc text-sm text-zinc-600 dark:text-zinc-400">
                                {plans.map((name) => (
                                    <li key={name}>{t(name)}</li>
                                ))}
                            </ul>
                        )}
                    </CardContent>
                </Card>

                {tenant_managed && canManage && (
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Upgrade')}</CardTitle>
                            {!stripe_enabled ? (
                                <CardDescription>
                                    {t('Set STRIPE_SECRET_KEY and price IDs to enable checkout.')}
                                </CardDescription>
                            ) : null}
                        </CardHeader>
                        <CardContent className="flex flex-wrap gap-3">
                            {paidPlans.map((name) => (
                                <Button
                                    key={name}
                                    variant={plan === name ? 'outline' : 'default'}
                                    disabled={!stripe_enabled || checkout.processing}
                                    onClick={() => startCheckout(name)}
                                >
                                    {t(name)}
                                </Button>
                            ))}
                        </CardContent>
                    </Card>
                )}

                {tenant_managed && canManage && stripe_customer && stripe_enabled && (
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Customer portal')}</CardTitle>
                        </CardHeader>
                        <CardContent>
                            <Button
                                variant="outline"
                                disabled={busy}
                                onClick={() => run((opts) => router.post(`${base}/billing/portal`, {}, opts))}
                            >
                                {t('Open billing portal')}
                            </Button>
                        </CardContent>
                    </Card>
                )}
            </div>
        </Page>
    );
}
