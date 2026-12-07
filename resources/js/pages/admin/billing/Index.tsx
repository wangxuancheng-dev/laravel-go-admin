import { Link, router, useForm } from '@inertiajs/react';

import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

type PlanOption = { slug: string; name: string };
type AddonOption = PlanOption & { description: string };

type Props = {
    plan: PlanOption;
    offers: PlanOption[] | null;
    addons: AddonOption[] | null;
    active_addons: AddonOption[] | null;
    subscribed: boolean;
    tenant_managed: boolean;
    stripe_enabled: boolean;
    stripe_customer: string | null;
};

export default function BillingIndex({
    plan,
    offers,
    addons,
    active_addons,
    subscribed,
    tenant_managed,
    stripe_enabled,
    stripe_customer,
}: Props) {
    const t = useT();
    const base = useBase();
    const canManage = useCan()('billing.manage');
    const checkout = useForm<{ plan: string; addons: string[] }>({ plan: '', addons: [] });
    const { busy, run } = useVisitLock();

    function startCheckout(target: string) {
        if (checkout.processing) return;
        checkout.transform((data) => ({ ...data, plan: target }));
        checkout.post(`${base}/billing/checkout`, { preserveScroll: true });
    }

    function toggleAddon(slug: string, on: boolean) {
        checkout.setData(
            'addons',
            on ? [...checkout.data.addons, slug] : checkout.data.addons.filter((item) => item !== slug),
        );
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
                        {active_addons?.length ? (
                            <div className="flex flex-wrap items-center gap-2">
                                <span className="text-sm text-zinc-500 dark:text-zinc-400">{t('Add-ons')}</span>
                                {active_addons.map((addon) => (
                                    <Badge key={addon.slug} variant="outline">
                                        {addon.name}
                                    </Badge>
                                ))}
                            </div>
                        ) : null}
                        {tenant_managed && stripe_customer && stripe_enabled ? (
                            <Button asChild variant="outline">
                                <Link href={`${base}/billing/invoices`}>{t('Invoices')}</Link>
                            </Button>
                        ) : null}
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
                        <CardContent className="space-y-4">
                            {!subscribed && addons?.length ? (
                                <div className="space-y-2">
                                    <div className="text-sm font-medium">{t('Add-ons')}</div>
                                    {addons.map((addon) => (
                                        <label key={addon.slug} className="flex items-start gap-2 text-sm">
                                            <Checkbox
                                                checked={checkout.data.addons.includes(addon.slug)}
                                                onCheckedChange={(on) => toggleAddon(addon.slug, on === true)}
                                                disabled={!stripe_enabled || checkout.processing}
                                            />
                                            <span>
                                                {addon.name}
                                                {addon.description ? (
                                                    <span className="block text-zinc-500 dark:text-zinc-400">
                                                        {addon.description}
                                                    </span>
                                                ) : null}
                                            </span>
                                        </label>
                                    ))}
                                </div>
                            ) : null}
                            <div className="flex flex-wrap gap-3">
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
                            </div>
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
