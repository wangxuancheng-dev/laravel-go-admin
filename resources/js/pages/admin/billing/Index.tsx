import { router, useForm } from '@inertiajs/react';

import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';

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

    function startCheckout(target: string) {
        checkout.setData('plan', target);
        checkout.post(`${base}/billing/checkout`, { preserveScroll: true });
    }

    return (
        <Page title={t('Billing')}>
            <div className="space-y-4">
                <Card>
                    <CardHeader>
                        <CardTitle>{t('Current plan')}</CardTitle>
                        <CardDescription>
                            {tenant_managed
                                ? t('Your workspace subscription and Stripe customer portal.')
                                : t('Plans are platform-managed.')}
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        <div className="flex items-center gap-2">
                            <Badge variant="secondary">{t(plan)}</Badge>
                            {!tenant_managed && (
                                <span className="text-sm text-zinc-500">{t('Connect a tenant to subscribe via Stripe.')}</span>
                            )}
                        </div>
                        {!tenant_managed && (
                            <ul className="list-inside list-disc text-sm text-zinc-600">
                                {plans.map((name) => (
                                    <li key={name}>
                                        {t(name)}
                                    </li>
                                ))}
                            </ul>
                        )}
                    </CardContent>
                </Card>

                {tenant_managed && canManage && (
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Upgrade')}</CardTitle>
                            <CardDescription>
                                {stripe_enabled
                                    ? t('Checkout opens Stripe to subscribe to a paid plan.')
                                    : t('Set STRIPE_SECRET_KEY and price IDs to enable checkout.')}
                            </CardDescription>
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
                            <CardDescription>{t('Update payment method or cancel in Stripe.')}</CardDescription>
                        </CardHeader>
                        <CardContent>
                            <Button
                                variant="outline"
                                onClick={() => router.post(`${base}/billing/portal`, {}, { preserveScroll: true })}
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