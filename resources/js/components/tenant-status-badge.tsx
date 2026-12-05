import { Badge } from '@/components/ui/badge';
import { useT } from '@/lib/i18n';
import type { TenantStatus } from '@/types';

const labels: Record<TenantStatus, string> = {
    pending: 'Pending',
    ready: 'Ready',
    suspended: 'Suspended',
};

export function TenantStatusBadge({ status }: { status: TenantStatus }) {
    const t = useT();
    return <Badge variant={status === 'ready' ? 'success' : 'secondary'}>{t(labels[status])}</Badge>;
}
