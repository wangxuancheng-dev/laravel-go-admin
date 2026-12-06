import { router, useForm } from '@inertiajs/react';

import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

type PlanOption = { slug: string; name: string };

type Props = {
    plan: PlanOption;
    offers: PlanOption[] | null;
    tenant_managed: boolean;
    stripe_enabled: boolean;
    stripe_customer: string | null;
};

export default function BillingIndex({ plan, offers, tenant_managed, stripe_enabled, stripe_customer }: Props) {
    const t = useT();
    const base = useBase();
    const canManage = useCan()('billing.manage');
    const checkout = useForm({ plan: '' });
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
                            <Badge variant="secondary">{t(plan.name || plan.slug)}</Badge>
                            {!tenant_managed && (
                                <span className="text-sm text-zinc-500 dark:text-zinc-400">
                                    {t('Connect a tenant to subscribe via Stripe.')}
                                </span>
                            )}
                        </div>
                    </CardContent>
                </Card>

                {tenant_managed && canManage && (
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Upgrade')}</CardTitle>
                            {!stripe_enabled ? (
                                <CardDescription>{t('Set STRIPE_SECRET_KEY to enable checkout.')}</CardDescription>
                            ) : !offers?.length ? (
                                <CardDescription>{t('No plan is on sale yet.')}</CardDescription>
                            ) : null}
                        </CardHeader>
                        <CardContent className="flex flex-wrap gap-3">
                            {(offers ?? []).map((offer) => (
                                <Button
                                    key={offer.slug}
                                    variant={plan.slug === offer.slug ? 'outline' : 'default'}
                                    disabled={!stripe_enabled || checkout.processing}
                                    onClick={() => startCheckout(offer.slug)}
                                >
                                    {t(offer.name)}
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
