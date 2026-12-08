import { Badge } from '@/components/ui/badge';
import { useT } from '@/lib/i18n';
import type { TenantMigrationStatus } from '@/types';

const labels: Record<TenantMigrationStatus, string> = {
    current: 'Up to date',
    pending: 'Needs migration',
    migrating: 'Migrating',
    failed: 'Migration failed',
};

export function TenantMigrationBadge({ status }: { status?: TenantMigrationStatus | null }) {
    const t = useT();
    if (!status) return null;
    if (status === 'current') return <Badge variant="success">{t(labels[status])}</Badge>;
    if (status === 'failed') {
        return <Badge className="border-transparent bg-red-100 text-red-800">{t(labels[status])}</Badge>;
    }
    if (status === 'migrating') {
        return (
            <Badge variant="secondary" className="gap-1">
                <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-zinc-500 dark:bg-zinc-400" />
                {t(labels[status])}
            </Badge>
        );
    }
    return <Badge variant="secondary">{t(labels[status])}</Badge>;
}
