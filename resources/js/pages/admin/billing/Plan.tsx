import { Fragment } from 'react';

import { Badge } from '@/components/ui/badge';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Page } from '@/components/page';
import { formatBytes, useFormatDateTime, useT } from '@/lib/i18n';

type PlanLimit = {
    slug: string;
    name: string;
    unit: string;
    value: number;
    used: number | null;
    /** Shown instead of the value, such as for files in the tenant's own bucket. */
    note?: string;
};

export default function Plan({
    plan,
    features,
    all_features: allFeatures,
    limits = [],
    trial_ends_at: trialEndsAt,
    plan_expires_at: planExpiresAt,
}: {
    plan: string;
    features: string[];
    all_features: { slug: string; name: string }[];
    limits?: PlanLimit[];
    trial_ends_at?: string | null;
    plan_expires_at?: string | null;
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const enabled = new Set(features);
    const deadline = planExpiresAt ?? trialEndsAt;
    const ended = deadline ? new Date(deadline).getTime() <= Date.now() : false;

    return (
        <Page title={t('My plan')}>
            <div className="space-y-6">
                <Card>
                    <CardHeader>
                        <CardTitle className="flex flex-wrap items-center gap-2">
                            {t('Current plan')}
                            <Badge variant="secondary">{t(plan)}</Badge>
                        </CardTitle>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        {deadline ? (
                            <p className={ended ? 'text-sm text-red-600' : 'text-sm text-zinc-600 dark:text-zinc-400'}>
                                {ended
                                    ? t('Ended {date}', { date: formatDateTime(deadline) })
                                    : planExpiresAt
                                      ? t('Expires {date}', { date: formatDateTime(deadline) })
                                      : t('Trial ends {date}', {
                                            date: formatDateTime(deadline),
                                        })}
                            </p>
                        ) : null}
                        <ul className="space-y-2 text-sm">
                            {allFeatures.map((feature) => (
                                <li key={feature.slug} className="flex items-center gap-2">
                                    <span
                                        className={
                                            enabled.has(feature.slug)
                                                ? 'text-emerald-700'
                                                : 'text-zinc-400 dark:text-zinc-500'
                                        }
                                    >
                                        {enabled.has(feature.slug) ? '✓' : '–'}
                                    </span>
                                    <span className={enabled.has(feature.slug) ? undefined : 'text-zinc-500'}>
                                        {t(feature.name)}
                                    </span>
                                </li>
                            ))}
                        </ul>
                    </CardContent>
                </Card>

                {limits.length > 0 ? (
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Plan limits')}</CardTitle>
                        </CardHeader>
                        <CardContent>
                            <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 text-sm">
                                {limits.map((limit) => (
                                    <Fragment key={limit.slug}>
                                        <dt className="text-zinc-500 dark:text-zinc-400">{t(limit.name)}</dt>
                                        <dd className="font-medium">{limitText(t, limit)}</dd>
                                    </Fragment>
                                ))}
                            </dl>
                        </CardContent>
                    </Card>
                ) : null}
            </div>
        </Page>
    );
}

function limitAmount(t: ReturnType<typeof useT>, unit: string, value: number) {
    if (unit === 'MB') return formatBytes(value * 1024 * 1024);
    if (unit === 'days') return t('{days} days', { days: value });
    return String(value);
}

function limitText(t: ReturnType<typeof useT>, limit: PlanLimit) {
    if (limit.note) return t(limit.note);
    if (limit.value <= 0) {
        return limit.used === null ? t('Unlimited') : `${limitAmount(t, limit.unit, limit.used)} / ${t('Unlimited')}`;
    }
    const cap = limitAmount(t, limit.unit, limit.value);
    return limit.used === null ? cap : `${limitAmount(t, limit.unit, limit.used)} / ${cap}`;
}
