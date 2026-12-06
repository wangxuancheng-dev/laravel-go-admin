import { Badge } from '@/components/ui/badge';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Page } from '@/components/page';
import { formatBytes, useFormatDateTime, useT } from '@/lib/i18n';

export default function Plan({
    plan,
    features,
    all_features: allFeatures,
    quota,
    own_storage: ownStorage = false,
    max_log_days: maxLogDays,
    trial_ends_at: trialEndsAt,
    plan_expires_at: planExpiresAt,
}: {
    plan: string;
    features: string[];
    all_features: { slug: string; name: string }[];
    quota?: {
        per_minute: number;
        per_day: number;
        storage_mb: number;
        users: number;
        backup_keep: number;
        log_days: number;
    };
    /** Files go to the tenant's own bucket, which the plan doesn't limit. */
    own_storage?: boolean;
    max_log_days: number;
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

                {quota ? (
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Plan limits')}</CardTitle>
                        </CardHeader>
                        <CardContent>
                            <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 text-sm">
                                <Limit label={t('Users')} value={quota.users || t('Unlimited')} />
                                <Limit
                                    label={t('Media storage')}
                                    value={
                                        ownStorage
                                            ? t('Own storage, unlimited')
                                            : quota.storage_mb > 0
                                              ? formatBytes(quota.storage_mb * 1024 * 1024)
                                              : t('Unlimited')
                                    }
                                />
                                <Limit
                                    label={t('API per minute, per token')}
                                    value={quota.per_minute || t('Unlimited')}
                                />
                                <Limit label={t('API per day')} value={quota.per_day || t('Unlimited')} />
                                <Limit label={t('Backups kept')} value={quota.backup_keep || t('All')} />
                                <Limit
                                    label={t('Log retention')}
                                    value={
                                        quota.log_days > 0
                                            ? t('Up to {days} days', { days: maxLogDays })
                                            : t('Unlimited')
                                    }
                                />
                            </dl>
                        </CardContent>
                    </Card>
                ) : null}
            </div>
        </Page>
    );
}

function Limit({ label, value }: { label: string; value: string | number }) {
    return (
        <>
            <dt className="text-zinc-500 dark:text-zinc-400">{label}</dt>
            <dd className="font-medium">{value}</dd>
        </>
    );
}
