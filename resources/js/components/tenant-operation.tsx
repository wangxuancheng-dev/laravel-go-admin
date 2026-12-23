import { router } from '@inertiajs/react';
import { RotateCcw } from 'lucide-react';

import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { type Translate, useT } from '@/lib/i18n';
import { useVisitLock } from '@/lib/visit-lock';
import type { TenantOperation, TenantOperationKind } from '@/types';

export const operationKindLabels: Record<TenantOperationKind, string> = {
    migrate: 'Migrate',
    backup: 'Back up',
    restore: 'Restore',
    delete: 'Delete',
    migrate_storage: 'Migrate storage',
};

export function OperationStatusBadge({ status }: { status: TenantOperation['status'] }) {
    const t = useT();
    if (status === 'succeeded') return <Badge variant="success">{t('Succeeded')}</Badge>;
    if (status === 'failed') return <Badge className="border-transparent bg-red-100 text-red-800">{t('Failed')}</Badge>;
    return (
        <Badge variant="secondary" className="gap-1">
            <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-zinc-500 dark:bg-zinc-400" />
            {status === 'queued' ? t('Queued') : t('Running')}
        </Badge>
    );
}

/** Whole seconds: the timestamps are stored to the second. */
export function operationDuration(operation: TenantOperation, t: Translate) {
    if (!operation.started_at || !operation.finished_at) return '-';
    const seconds = Math.round((Date.parse(operation.finished_at) - Date.parse(operation.started_at)) / 1000);
    if (seconds < 60) return t('{seconds} s', { seconds });
    const minutes = Math.floor(seconds / 60) % 60;
    if (seconds < 3600) return t('{minutes} min {seconds} s', { minutes, seconds: seconds % 60 });
    return t('{hours} h {minutes} min {seconds} s', {
        hours: Math.floor(seconds / 3600),
        minutes,
        seconds: seconds % 60,
    });
}

export function canRetryOperation(operation: TenantOperation) {
    return operation.status === 'failed';
}

/** Queues a failed operation again from where it stopped: same kind, same backup. */
export function RetryOperationButton({ operation }: { operation: TenantOperation }) {
    const t = useT();
    const { busy, confirmThen } = useVisitLock();
    if (!canRetryOperation(operation)) return null;

    async function retry() {
        const kind = t(operationKindLabels[operation.kind] ?? operation.kind);
        const destructive = operation.kind === 'restore' || operation.kind === 'delete';
        await confirmThen(
            {
                title: t('Retry {kind} on {tenant}?', {
                    kind,
                    tenant: operation.tenant_code,
                }),
                description: destructive
                    ? t("This runs the same {kind} again and can replace or remove the tenant's data.", { kind })
                    : t('This queues the same operation again.'),
                confirmLabel: t('Retry'),
                destructive,
            },
            (opts) => router.post(`/platform/operations/${operation.id}/retry`, {}, opts),
        );
    }

    return (
        <Button size="sm" variant="outline" disabled={busy} onClick={retry}>
            <RotateCcw className="h-3.5 w-3.5" />
            {t('Retry')}
        </Button>
    );
}

RetryOperationButton.isEmpty = (props: { operation: TenantOperation }) => !canRetryOperation(props.operation);
