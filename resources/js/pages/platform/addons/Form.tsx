import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { useMemo } from 'react';

import { SelectField, SwitchField, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { StripePricesLink } from '@/components/stripe-prices-link';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useCurrencies } from '@/lib/currencies';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { stripePriceSelectOptions, type StripePriceOption } from '@/lib/stripe-prices';
import type { PlanAddon } from '@/types';

export default function AddonForm({
    addon,
    addons,
    stripe_prices = [],
    stripe_prices_url = '',
}: {
    addon: PlanAddon | null;
    addons: PlanAddon[];
    stripe_prices?: StripePriceOption[];
    stripe_prices_url?: string;
}) {
    const t = useT();
    const currencies = useCurrencies();
    const form = useForm({
        slug: addon?.slug ?? '',
        name: addon?.name ?? '',
        stripe_price: addon?.stripe_price ?? '',
        description: addon?.description ?? '',
        enabled: addon?.enabled ?? true,
        sort: addon?.sort ?? (addons.at(-1)?.sort ?? 0) + 10,
    });
    useUnsavedChanges(form.isDirty && !form.processing);

    const stripePriceOptions = useMemo(
        () => stripePriceSelectOptions(stripe_prices, currencies),
        [stripe_prices, currencies],
    );

    function submit(event: FormEvent) {
        event.preventDefault();
        if (addon) form.put(`/platform/addons/${addon.id}`);
        else form.post('/platform/addons');
    }

    return (
        <Page title={addon ? t('Edit add-on') : t('New add-on')}>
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
                            disabled={Boolean(addon)}
                            hint={
                                addon
                                    ? undefined
                                    : t("Tenants and Stripe refer to the add-on by it; it can't change later.")
                            }
                            value={form.data.slug}
                            onChange={(e) => form.setData('slug', e.target.value)}
                            error={form.errors.slug}
                        />
                        <SelectField
                            id="stripe_price"
                            label={t('Stripe price')}
                            labelAction={<StripePricesLink href={stripe_prices_url} />}
                            value={form.data.stripe_price}
                            onChange={(value) => form.setData('stripe_price', value)}
                            options={stripePriceOptions}
                            error={form.errors.stripe_price}
                        />
                        <TextField
                            id="description"
                            label={t('Description')}
                            value={form.data.description}
                            onChange={(e) => form.setData('description', e.target.value)}
                            error={form.errors.description}
                        />
                        <SwitchField
                            id="enabled"
                            label={t('Offer at checkout')}
                            checked={form.data.enabled}
                            onCheckedChange={(checked) => form.setData('enabled', checked)}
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
                                <Link href="/platform/addons">{t('Cancel')}</Link>
                            </Button>
                        </div>
                    </form>
                </CardContent>
            </Card>
        </Page>
    );
}
