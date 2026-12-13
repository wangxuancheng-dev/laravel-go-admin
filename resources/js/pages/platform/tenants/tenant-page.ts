import type { VisitHelperOptions } from '@inertiajs/core';
import { router } from '@inertiajs/react';

import { useVisitLock } from '@/lib/visit-lock';
import type { Tenant, TenantOperation, TenantOperationKind } from '@/types';

/**
 * What the cards on the tenant page share. They take one visit lock, so two
 * actions never run at once; locked also holds while a queued operation runs.
 */
export function useTenantPage(tenant: Tenant, operations: TenantOperation[]) {
    const lock = useVisitLock();
    const path = `/platform/tenants/${tenant.id}`;
    const active = operations.some((op) => op.status === 'queued' || op.status === 'running');
    const operate = (kind: TenantOperationKind, backup = '', opts: VisitHelperOptions = lock.visit()) =>
        router.post(`${path}/operations`, { kind, backup }, opts);

    return { ...lock, tenant, path, active, locked: lock.busy || active, operate };
}

export type TenantPage = ReturnType<typeof useTenantPage>;
