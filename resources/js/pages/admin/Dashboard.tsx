import { Link, usePage } from '@inertiajs/react';

import { StatCard } from '@/components/stat-card';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';
import type { SharedProps } from '@/types';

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
    stats: { users: number; roles: number };
    onboarding?: ChecklistItem[];
    show_onboarding?: boolean;
}) {
    const { auth } = usePage<SharedProps>().props;
    const t = useT();
    const base = useBase();

    return (
        <Page title={t('Dashboard')}>
            <div className="space-y-6">
                <p className="text-sm text-zinc-600">{t('Welcome back, {name}.', { name: auth.user?.name ?? '' })}</p>
                <div className="grid gap-4 md:grid-cols-3">
                    <StatCard title={t('Users')} value={stats.users} />
                    <StatCard title={t('Roles')} value={stats.roles} />
                </div>
                {show_onboarding && onboarding ? (
                    <div className="space-y-3 rounded-lg border border-zinc-200 bg-white p-4">
                        <h2 className="text-sm font-semibold">{t('Get started')}</h2>
                        <p className="text-sm text-zinc-600">{t('A short checklist for a new workspace.')}</p>
                        <ul className="space-y-2">
                            {onboarding.map((item) => (
                                <li key={item.key} className="flex items-center justify-between gap-3 text-sm">
                                    <span className={item.done ? 'text-zinc-400 line-through' : ''}>
                                        {t(item.label)}
                                        {item.optional ? ` (${t('optional')})` : ''}
                                    </span>
                                    {!item.done ? (
                                        <Button asChild variant="outline" size="sm">
                                            <Link href={`${base}${item.href}`}>{t('Open')}</Link>
                                        </Button>
                                    ) : (
                                        <span className="text-xs text-emerald-700">{t('Done')}</span>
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
