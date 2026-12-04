import { Badge } from '@/components/ui/badge';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Page } from '@/components/page';
import { useT } from '@/lib/i18n';

export default function Plan({
    plan,
    features,
    all_features: allFeatures,
    quota,
}: {
    plan: string;
    features: string[];
    all_features: string[];
    quota?: { per_minute: number; per_day: number };
    trial_ends_at?: string | null;
    plan_expires_at?: string | null;
}) {
    const t = useT();
    const enabled = new Set(features);

    return (
        <Page title={t('My plan')}>
            <div className="space-y-6">
                <Card>
                    <CardHeader>
                        <CardTitle className="flex items-center gap-2">
                            {t('Current plan')}
                            <Badge variant="secondary">{t(plan)}</Badge>
                        </CardTitle>
                        <CardDescription>{t('Features unlocked by your workspace plan.')}</CardDescription>
                    </CardHeader>
                    <CardContent>
                        <ul className="space-y-2 text-sm">
                            {allFeatures.map((feature) => (
                                <li key={feature} className="flex items-center gap-2">
                                    <span className={enabled.has(feature) ? 'text-emerald-700' : 'text-zinc-400'}>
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
                            <CardDescription>{t('Rate limits for authenticated /api/v1 traffic.')}</CardDescription>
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
                        </CardContent>
                    </Card>
                ) : null}
            </div>
        </Page>
    );
}
