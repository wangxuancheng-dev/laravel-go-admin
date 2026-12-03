import { usePage } from '@inertiajs/react';

import { StatCard } from '@/components/stat-card';
import { Page } from '@/components/page';
import { useT } from '@/lib/i18n';
import type { SharedProps } from '@/types';

export default function Dashboard({ stats }: { stats: { users: number; roles: number } }) {
    const { auth } = usePage<SharedProps>().props;
    const t = useT();

    return (
        <Page title={t('Dashboard')}>
            <div className="space-y-6">
                <p className="text-sm text-zinc-600">{t('Welcome back, {name}.', { name: auth.user?.name ?? '' })}</p>
                <div className="grid gap-4 md:grid-cols-3">
                    <StatCard title={t('Users')} value={stats.users} />
                    <StatCard title={t('Roles')} value={stats.roles} />
                </div>
            </div>
        </Page>
    );
}
