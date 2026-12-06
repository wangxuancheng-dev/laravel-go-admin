import { Link } from '@inertiajs/react';

import { StatCard } from '@/components/stat-card';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';

type ChecklistItem = {
    key: string;
    done: boolean;
    href: string;
    label: string;
    optional?: boolean;
};

export default function Dashboard({
    stats,
    onboarding,
    show_onboarding,
}: {
    stats: { users: number; roles: number; online?: number };
    onboarding?: ChecklistItem[];
    show_onboarding?: boolean;
}) {
    const t = useT();
    const base = useBase();

    return (
        <Page title={t('Dashboard')}>
            <div className="space-y-6">
                <div className="grid gap-4 sm:grid-cols-2 md:grid-cols-3">
                    <StatCard title={t('Users')} value={stats.users} href={`${base}/users`} />
                    <StatCard title={t('Roles')} value={stats.roles} href={`${base}/roles`} />
                    {stats.online !== undefined && (
                        <StatCard title={t('Online now')} value={stats.online} href={`${base}/users?online=1`} />
                    )}
                </div>
                {show_onboarding && onboarding ? (
                    <div className="space-y-3 rounded-lg border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900 p-4">
                        <h2 className="text-sm font-semibold">{t('Get started')}</h2>
                        <ul className="space-y-2">
                            {onboarding.map((item) => (
                                <li
                                    key={item.key}
                                    className="flex flex-col gap-2 text-sm sm:flex-row sm:items-center sm:justify-between sm:gap-3"
                                >
                                    <span
                                        className={
                                            item.done
                                                ? 'min-w-0 text-zinc-400 dark:text-zinc-500 line-through'
                                                : 'min-w-0 break-words'
                                        }
                                    >
                                        {t(item.label)}
                                        {item.optional ? ` (${t('optional')})` : ''}
                                    </span>
                                    {!item.done ? (
                                        <Button asChild variant="outline" size="sm" className="w-fit shrink-0">
                                            <Link href={`${base}${item.href}`}>{t('Open')}</Link>
                                        </Button>
                                    ) : (
                                        <span className="shrink-0 text-xs text-emerald-700">{t('Done')}</span>
                                    )}
                                </li>
                            ))}
                        </ul>
                    </div>
                ) : null}
            </div>
        </Page>
    );
}
