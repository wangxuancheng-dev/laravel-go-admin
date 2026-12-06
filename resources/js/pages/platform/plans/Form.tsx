import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { SelectField, SwitchField, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import type { Plan } from '@/types';

export default function PlanForm({ plan, plans }: { plan: Plan | null; plans: Plan[] }) {
    const t = useT();
    const form = useForm({
        slug: plan?.slug ?? '',
        name: plan?.name ?? '',
        based_on: plans[0]?.slug ?? '',
        stripe_price: plan?.stripe_price ?? '',
        self_serve: plan?.self_serve ?? false,
        sort: plan?.sort ?? (plans.at(-1)?.sort ?? 0) + 10,
    });
    useUnsavedChanges(form.isDirty && !form.processing);

    function submit(event: FormEvent) {
        event.preventDefault();
        if (plan) form.put(`/platform/plans/${plan.id}`);
        else form.post('/platform/plans');
    }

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
                        <SwitchField
                            id="self_serve"
                            label={t('Offer at checkout')}
                            description={t('Tenants can subscribe to it themselves; it needs a Stripe price.')}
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
