import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { useMemo } from 'react';

import { SelectField, SwitchField, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { currencySelectOptions, useCurrencies } from '@/lib/currencies';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { normalizePeriodUnit, type PeriodUnit } from '@/lib/plan-period';
import type { Plan } from '@/types';

function initialPayDays(plan: Plan | null): string {
    const unit = normalizePeriodUnit(plan?.pay_period_unit ?? (plan ? 'day' : 'month'));
    if (unit !== 'day') {
        return '1';
    }
    return String(plan?.pay_days && plan.pay_days > 0 ? plan.pay_days : 30);
}

export default function PlanForm({ plan, plans }: { plan: Plan | null; plans: Plan[] }) {
    const t = useT();
    const currencies = useCurrencies();
    const form = useForm({
        slug: plan?.slug ?? '',
        name: plan?.name ?? '',
        based_on: plans[0]?.slug ?? '',
        stripe_price: plan?.stripe_price ?? '',
        // Keep amount/days as strings so the inputs can be cleared while typing
        // (Number(x) || 0 forces a sticky 0).
        pay_amount: plan?.pay_amount ? String(plan.pay_amount) : '',
        pay_currency: (plan?.pay_currency ?? '').toUpperCase(),
        pay_period_unit: normalizePeriodUnit(plan?.pay_period_unit ?? (plan ? 'day' : 'month')),
        pay_days: initialPayDays(plan),
        self_serve: plan?.self_serve ?? false,
        sort: plan?.sort ?? (plans.at(-1)?.sort ?? 0) + 10,
    });
    useUnsavedChanges(form.isDirty && !form.processing);

    const currencyOptions = useMemo(
        () => currencySelectOptions(currencies, { current: form.data.pay_currency, translate: t }),
        [currencies, form.data.pay_currency, t],
    );
    const periodUnitOptions = useMemo(
        () => [
            { value: 'month', label: t('Month') },
            { value: 'quarter', label: t('Quarter') },
            { value: 'year', label: t('Year') },
            { value: 'day', label: t('Days') },
        ],
        [t],
    );

    function setPeriodUnit(unit: PeriodUnit) {
        form.setData((data) => ({
            ...data,
            pay_period_unit: unit,
            // Month/quarter/year are always one period; only days need a count.
            pay_days: unit === 'day' ? (data.pay_period_unit === 'day' ? data.pay_days : '30') : '1',
        }));
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        const unit = normalizePeriodUnit(form.data.pay_period_unit);
        form.transform((data) => ({
            ...data,
            pay_amount: data.pay_amount === '' ? 0 : Number(data.pay_amount),
            pay_period_unit: unit,
            pay_days: unit === 'day' ? Math.max(1, Math.floor(Number(data.pay_days)) || 30) : 1,
        }));
        if (plan) form.put(`/platform/plans/${plan.id}`);
        else form.post('/platform/plans');
    }

    const periodUnit = normalizePeriodUnit(form.data.pay_period_unit);

    return (
        <Page title={plan ? t('Edit plan') : t('New plan')}>
            <Card>
                <CardContent className="p-6">
                    <form className="max-w-xl space-y-4" onSubmit={submit}>
                        <TextField
                            id="name"
                            label={t('Name')}
                            required
                            value={form.data.name}
                            onChange={(e) => form.setData('name', e.target.value)}
                            error={form.errors.name}
                        />
                        <TextField
                            id="slug"
                            label={t('Slug')}
                            required
                            disabled={Boolean(plan)}
                            hint={
                                plan
                                    ? undefined
                                    : t("Tenants and Stripe refer to the plan by it; it can't change later.")
                            }
                            value={form.data.slug}
                            onChange={(e) => form.setData('slug', e.target.value)}
                            error={form.errors.slug}
                        />
                        {plan ? null : (
                            <SelectField
                                id="based_on"
                                label={t('Based on')}
                                hint={t('The new plan starts with its features and limits.')}
                                value={form.data.based_on}
                                onChange={(value) => form.setData('based_on', value)}
                                options={plans.map((p) => ({ value: p.slug, label: p.name }))}
                                error={form.errors.based_on}
                            />
                        )}
                        <TextField
                            id="stripe_price"
                            label={t('Stripe price ID')}
                            placeholder="price_..."
                            value={form.data.stripe_price}
                            onChange={(e) => form.setData('stripe_price', e.target.value)}
                            error={form.errors.stripe_price}
                        />
                        <div className="grid gap-4 sm:grid-cols-2">
                            <TextField
                                id="pay_amount"
                                type="number"
                                min={0}
                                label={t('Payment price')}
                                hint={t('Whole currency units for one period; 0 turns payment products off.')}
                                value={form.data.pay_amount}
                                onChange={(e) => form.setData('pay_amount', e.target.value)}
                                error={form.errors.pay_amount}
                            />
                            <SelectField
                                id="pay_currency"
                                label={t('Currency')}
                                value={form.data.pay_currency}
                                onChange={(value) => form.setData('pay_currency', value)}
                                options={currencyOptions}
                                allowEmpty
                                emptyLabel={t('None')}
                                error={form.errors.pay_currency}
                            />
                            <SelectField
                                id="pay_period_unit"
                                label={t('Billing period')}
                                value={periodUnit}
                                onChange={(value) => setPeriodUnit(value as PeriodUnit)}
                                options={periodUnitOptions}
                                error={form.errors.pay_period_unit}
                            />
                            {periodUnit === 'day' ? (
                                <TextField
                                    id="pay_days"
                                    type="number"
                                    min={1}
                                    label={t('Days per payment')}
                                    value={form.data.pay_days}
                                    onChange={(e) => form.setData('pay_days', e.target.value)}
                                    error={form.errors.pay_days}
                                />
                            ) : null}
                        </div>
                        <SwitchField
                            id="self_serve"
                            label={t('Offer at checkout')}
                            description={t(
                                'Tenants can subscribe to it themselves; it needs a Stripe price or a payment price.',
                            )}
                            checked={form.data.self_serve}
                            onCheckedChange={(checked) => form.setData('self_serve', checked)}
                        />
                        <TextField
                            id="sort"
                            type="number"
                            min={0}
                            label={t('Order')}
                            value={form.data.sort}
                            onChange={(e) => form.setData('sort', Number(e.target.value) || 0)}
                            error={form.errors.sort}
                        />
                        <div className="flex gap-2">
                            <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                            <Button asChild variant="outline">
                                <Link href="/platform/plans">{t('Cancel')}</Link>
                            </Button>
                        </div>
                    </form>
                </CardContent>
            </Card>
        </Page>
    );
}
