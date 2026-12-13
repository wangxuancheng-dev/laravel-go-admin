import { router } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import { ComboboxField, DateField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { lastLocalDay, useTimezone } from '@/lib/timezone';
import { planName } from '@/lib/utils';
import type { Plan } from '@/types';

import type { TenantPage } from './tenant-page';

export function PlanCard({ page, plans }: { page: TenantPage; plans: Plan[] }) {
    const t = useT();
    const timezone = useTimezone();
    const { tenant, busy, path, confirmThen } = page;
    const savedTrial = lastLocalDay(timezone, tenant.trial_ends_at);
    const savedExpiry = lastLocalDay(timezone, tenant.plan_expires_at);
    const [plan, setPlan] = useState(tenant.plan);
    const [trialEnds, setTrialEnds] = useState(savedTrial);
    const [planExpires, setPlanExpires] = useState(savedExpiry);
    useEffect(() => {
        setPlan(tenant.plan);
        setTrialEnds(savedTrial);
        setPlanExpires(savedExpiry);
    }, [tenant.plan, savedTrial, savedExpiry]);
    const changed = plan !== tenant.plan || trialEnds !== savedTrial || planExpires !== savedExpiry;
    useUnsavedChanges(changed);

    async function save() {
        await confirmThen(
            {
                title: t('Save the plan of "{name}" as {plan}?', {
                    name: tenant.name,
                    plan: t(planName(plans, plan)),
                }),
                description: t('Features not included in the new plan are turned off right away.'),
                confirmLabel: t('Save plan'),
            },
            (opts) =>
                router.put(
                    `${path}/plan`,
                    { plan, trial_ends_at: trialEnds, plan_expires_at: planExpires, tz: timezone },
                    opts,
                ),
        );
    }

    return (
        <Card>
            <CardHeader>
                <CardTitle>{t('Plan')}</CardTitle>
            </CardHeader>
            <CardContent className="space-y-3">
                <ComboboxField
                    id="plan"
                    label={t('Plan')}
                    options={plans.map((p) => ({ value: p.slug, label: t(p.name) }))}
                    value={plan}
                    onChange={setPlan}
                />
                <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-1">
                    <DateField
                        id="trial-ends"
                        label={t('Trial ends')}
                        value={trialEnds}
                        disabled={busy}
                        onChange={setTrialEnds}
                    />
                    <DateField
                        id="plan-expires"
                        label={t('Plan expires')}
                        value={planExpires}
                        disabled={busy}
                        onChange={setPlanExpires}
                    />
                </div>
                <p className="text-xs text-zinc-500 dark:text-zinc-400">
                    {t('The plan drops to free after the last day. Leave a date empty for no limit.')}
                </p>
                <Button disabled={busy || !changed} onClick={save}>
                    {t('Save plan')}
                </Button>
            </CardContent>
        </Card>
    );
}
