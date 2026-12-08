import { Link, router, useForm } from '@inertiajs/react';

import { useConfirm } from '@/components/confirm-dialog';
import { Page } from '@/components/page';
import { PlanDeadline } from '@/components/plan-deadline';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import { useFormatAmount } from '@/lib/amount';
import { useT } from '@/lib/i18n';
import { formatPayPeriod } from '@/lib/plan-period';
import { useBase, useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

type PlanOption = { slug: string; name: string };
type AddonOption = PlanOption & { description: string };
type PayOption = PlanOption & { amount: number; currency: string; period_unit: string; days: number };
type PayMethod = { id: number; name: string; provider: string; currency: string };
type WalletOption = PayOption & { scale: number };
type WalletBalance = { currency: string; scale: number; balance: number };

type Props = {
    plan: PlanOption;
    offers: PlanOption[] | null;
    addons: AddonOption[] | null;
    active_addons: AddonOption[] | null;
    subscribed: boolean;
    tenant_managed: boolean;
    stripe_enabled: boolean;
    stripe_customer: string | null;
    pay_options: PayOption[] | null;
    pay_methods: PayMethod[] | null;
    wallet_options: WalletOption[] | null;
    wallet_balances: WalletBalance[] | null;
    trial_ends_at?: string | null;
    plan_expires_at?: string | null;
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
    pay_options,
    pay_methods,
    wallet_options,
    wallet_balances,
    trial_ends_at: trialEndsAt,
    plan_expires_at: planExpiresAt,
}: Props) {
    const t = useT();
    const base = useBase();
    const confirm = useConfirm();
    const formatAmount = useFormatAmount();
    const canManage = useCan()('billing.manage');
    const checkout = useForm<{ plan: string; addons: string[]; product_id: number; wallet: boolean }>({
        plan: '',
        addons: [],
        product_id: 0,
        wallet: false,
    });
    const { busy, run } = useVisitLock();

    function startCheckout(target: string) {
        if (checkout.processing) return;
        checkout.transform((data) => ({ ...data, plan: target, product_id: 0, wallet: false }));
        checkout.post(`${base}/billing/checkout`, { preserveScroll: true });
    }

    function payWith(target: string, productId: number) {
        if (checkout.processing) return;
        checkout.transform((data) => ({
            ...data,
            plan: target,
            addons: [],
            product_id: productId,
            wallet: false,
        }));
        checkout.post(`${base}/billing/checkout`, { preserveScroll: true });
    }

    async function payWithWallet(option: WalletOption) {
        if (checkout.processing) return;
        const charge = formatAmount(option.amount * Math.max(option.scale, 1), option.scale, option.currency);
        const ok = await confirm({
            title: t('Renew with balance?'),
            description: t('Debit {amount} for {plan} ({period}).', {
                amount: charge,
                plan: t(option.name),
                period: formatPayPeriod(option.period_unit, option.days, t),
            }),
            confirmLabel: t('Renew'),
        });
        if (!ok) return;
        checkout.transform((data) => ({
            ...data,
            plan: option.slug,
            addons: [],
            product_id: 0,
            wallet: true,
        }));
        checkout.post(`${base}/billing/checkout`, { preserveScroll: true });
    }

    function toggleAddon(slug: string, on: boolean) {
        checkout.setData(
            'addons',
            on ? [...checkout.data.addons, slug] : checkout.data.addons.filter((item) => item !== slug),
        );
    }

    const canPay = tenant_managed && canManage && !subscribed && Boolean(pay_options?.length);
    const canWalletPay = tenant_managed && canManage && !subscribed && Boolean(wallet_options?.length);
    const showBalances = tenant_managed && Boolean(wallet_balances?.length);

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
                        <PlanDeadline planExpiresAt={planExpiresAt} trialEndsAt={trialEndsAt} />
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
                        {showBalances ? (
                            <div className="flex flex-wrap items-center gap-2">
                                <span className="text-sm text-zinc-500 dark:text-zinc-400">{t('Balance')}</span>
                                {(wallet_balances ?? []).map((account) => (
                                    <Badge key={`${account.currency}:${account.scale}`} variant="outline">
                                        {formatAmount(account.balance, account.scale, account.currency)}
                                    </Badge>
                                ))}
                                <Link
                                    href={`${base}/wallet`}
                                    className="text-sm text-zinc-600 underline-offset-4 hover:underline dark:text-zinc-300"
                                >
                                    {t('Wallet')}
                                </Link>
                            </div>
                        ) : null}
                        {tenant_managed && stripe_customer && stripe_enabled ? (
                            <Button asChild variant="outline">
                                <Link href={`${base}/billing/invoices`}>{t('Invoices')}</Link>
                            </Button>
                        ) : null}
                    </CardContent>
                </Card>

                {tenant_managed && canManage && (stripe_enabled || !canPay) && (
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

                {canPay && (
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Pay for a plan')}</CardTitle>
                        </CardHeader>
                        <CardContent className="space-y-4">
                            {(pay_methods ?? []).map((method) => {
                                const options = (pay_options ?? []).filter(
                                    (o) => o.currency.toLowerCase() === method.currency.toLowerCase(),
                                );
                                if (!options.length) return null;
                                return (
                                    <div key={method.id} className="space-y-2">
                                        <div className="text-sm font-medium">{method.name}</div>
                                        <div className="flex flex-wrap gap-3">
                                            {options.map((option) => (
                                                <Button
                                                    key={`${method.id}:${option.slug}`}
                                                    variant={plan.slug === option.slug ? 'outline' : 'default'}
                                                    disabled={checkout.processing}
                                                    onClick={() => payWith(option.slug, method.id)}
                                                >
                                                    {t(option.name)} · {option.amount.toLocaleString()}{' '}
                                                    {option.currency.toUpperCase()} /{' '}
                                                    {formatPayPeriod(option.period_unit, option.days, t)}
                                                </Button>
                                            ))}
                                        </div>
                                    </div>
                                );
                            })}
                        </CardContent>
                    </Card>
                )}

                {canWalletPay && (
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Pay with balance')}</CardTitle>
                        </CardHeader>
                        <CardContent className="flex flex-wrap gap-3">
                            {(wallet_options ?? []).map((option) => (
                                <Button
                                    key={`wallet:${option.slug}:${option.scale}`}
                                    variant={plan.slug === option.slug ? 'outline' : 'default'}
                                    disabled={checkout.processing}
                                    onClick={() => payWithWallet(option)}
                                >
                                    {t(option.name)} · {option.amount.toLocaleString()} {option.currency.toUpperCase()}{' '}
                                    / {formatPayPeriod(option.period_unit, option.days, t)}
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
