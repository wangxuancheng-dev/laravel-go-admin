import { StatCard } from '@/components/stat-card';
import { Page } from '@/components/page';
import { useT } from '@/lib/i18n';

export default function PlatformDashboard({ stats }: { stats: { tenants: number; ready: number } }) {
    const t = useT();

    return (
        <Page title={t('Platform dashboard')}>
            <div className="grid gap-4 md:grid-cols-3">
                <StatCard title={t('Tenants')} value={stats.tenants} />
                <StatCard title={t('Ready')} value={stats.ready} />
            </div>
        </Page>
    );
}
