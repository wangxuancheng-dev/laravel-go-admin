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
    trial_ends_at: trialEndsAt,
    plan_expires_at: planExpiresAt,
}: {
    plan: string;
    features: string[];
    all_features: string[];
    quota?: { per_minute: number; per_day: number; storage_mb: number };
    /** Files go to the tenant's own bucket, which the plan doesn't limit. */
    own_storage?: boolean;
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
                                <li key={feature} className="flex items-center gap-2">
                                    <span
                                        className={
                                            enabled.has(feature)
                                                ? 'text-emerald-700'
                                                : 'text-zinc-400 dark:text-zinc-500'
                                        }
                                    >
                                        {enabled.has(feature) ? '✓' : '–'}
                                    </span>
                                    <span className="font-mono text-xs">{t(feature)}</span>
                                </li>
                            ))}
                        </ul>
                    </CardContent>
                </Card>

                {quota ? (
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('API quotas')}</CardTitle>
                        </CardHeader>
                        <CardContent className="space-y-2 text-sm">
                            <p>
                                {t('Per minute')}: <span className="font-medium">{quota.per_minute}</span>
                            </p>
                            <p>
                                {t('Per day')}:{' '}
                                <span className="font-medium">
                                    {quota.per_day > 0 ? quota.per_day : t('Unlimited')}
                                </span>
                            </p>
                            <p>
                                {t('Media storage')}:{' '}
                                <span className="font-medium">
                                    {ownStorage
                                        ? t('Own storage, unlimited')
                                        : quota.storage_mb > 0
                                          ? formatBytes(quota.storage_mb * 1024 * 1024)
                                          : t('Unlimited')}
                                </span>
                            </p>
                        </CardContent>
                    </Card>
                ) : null}
            </div>
        </Page>
    );
}
