import { Link } from '@inertiajs/react';

import { ActivityHistory, type HistoryEntry, type HistoryLabels } from '@/components/activity-history';
import type { DatabaseDefaults } from '@/components/database-url-fields';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';
import { usePollWhile } from '@/lib/poll';
import { useCan } from '@/lib/utils';
import type {
    BackupPolicy,
    ImpersonationToken,
    Plan,
    Tenant,
    TenantBackup,
    TenantOperation,
    TenantStorageSummary,
} from '@/types';

import { AccessCard, type InviteRow } from './AccessCard';
import { DangerZoneCard, MaintenanceCard } from './MaintenanceCards';
import { PlanCard } from './PlanCard';
import { TenantDetails } from './TenantDetails';
import { BackupsCard, OperationsCard } from './TenantTables';
import { useTenantPage } from './tenant-page';

type Props = {
    tenant: Tenant;
    database_url: string;
    database_defaults?: DatabaseDefaults | null;
    storage: TenantStorageSummary;
    operations: TenantOperation[];
    /** Deferred: undefined while loading. */
    pending_migrations?: string[];
    invites?: InviteRow[];
    backups: TenantBackup[];
    backup_policy: BackupPolicy;
    plans: Plan[];
    impersonation?: ImpersonationToken | null;
    tenant_users?: string[];
    /** Deferred: undefined while loading; empty without platform.tenants.manage. */
    all_tags?: string[];
    stripe_url?: string;
    /** Deferred: undefined while loading; empty without logs.view. */
    history?: HistoryEntry[];
};

export default function TenantShow({
    tenant,
    database_url,
    database_defaults,
    storage,
    operations,
    pending_migrations,
    invites = [],
    backups,
    backup_policy,
    plans,
    impersonation,
    tenant_users,
    all_tags,
    stripe_url,
    history,
}: Props) {
    const t = useT();
    const can = useCan();
    const manage = can('platform.tenants.manage');
    const page = useTenantPage(tenant, operations);

    // Operations run on a queue worker; refresh while one is unfinished.
    usePollWhile(page.active, [
        'tenant',
        'operations',
        'pending_migrations',
        'invites',
        'backups',
        'database_url',
        'storage',
        'impersonation',
        'plans',
    ]);

    return (
        <Page
            title={tenant.name}
            actions={
                <Button asChild variant="outline">
                    <Link href="/platform/tenants">{t('All tenants')}</Link>
                </Button>
            }
        >
            <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_22rem] xl:items-start">
                <div className="min-w-0 space-y-6">
                    <TenantDetails
                        page={page}
                        manage={manage}
                        plans={plans}
                        databaseURL={database_url}
                        storage={storage}
                        pendingMigrations={pending_migrations}
                        stripeURL={stripe_url}
                        allTags={all_tags}
                    />
                    <BackupsCard page={page} manage={manage} backups={backups} policy={backup_policy} />
                    <OperationsCard operations={operations} manage={manage} locked={page.locked} />
                    {can('logs.view') ? <ActivityHistory entries={history} labels={tenantHistoryLabels} /> : null}
                </div>

                {manage && (
                    <div className="min-w-0 space-y-6">
                        <LinkCard
                            title={t('Payment products')}
                            href={`/platform/payments/tenants/${tenant.id}/products`}
                            label={t('Grant payment products')}
                        />
                        {can('platform.app_builds.manage') ? (
                            <LinkCard title={t('Member app')} href={`${page.path}/app`} label={t('Build the app')} />
                        ) : null}
                        <LinkCard title={t('Wallet')} href={`${page.path}/wallet`} label={t('Adjust wallet')} />
                        <PlanCard page={page} plans={plans} />
                        <AccessCard
                            page={page}
                            impersonation={impersonation}
                            tenantUsers={tenant_users}
                            invites={invites}
                        />
                        <MaintenanceCard page={page} />
                        <DangerZoneCard page={page} storage={storage} databaseDefaults={database_defaults} />
                    </div>
                )}
            </div>
        </Page>
    );
}

function LinkCard({ title, href, label }: { title: string; href: string; label: string }) {
    return (
        <Card>
            <CardHeader>
                <CardTitle>{title}</CardTitle>
            </CardHeader>
            <CardContent>
                <Button asChild variant="outline">
                    <Link href={href}>{label}</Link>
                </Button>
            </CardContent>
        </Card>
    );
}

const tenantHistoryLabels: HistoryLabels = {
    'PUT ': 'Edited',
    'PUT /plan': 'Changed plan',
    'POST /suspension': 'Suspended the tenant',
    'DELETE /suspension': 'Resumed the tenant',
    'POST /operations': 'Queued an operation',
    'PUT /database': 'Moved database',
    'PUT /storage': 'Changed file storage',
    'DELETE /storage': 'Reset file storage',
    'POST /impersonation': 'Signed in as a tenant user',
    'POST /invites': 'Created an invite',
    'DELETE /invites/{id}': 'Revoked an invite',
    'POST /domains/{id}/verify': 'Verified a domain',
    'PUT /domains/{id}': 'Changed what a domain serves',
    'POST /wallet/adjustments': 'Adjusted wallet balance',
    'PUT /app': 'Changed the member app',
    'POST /app/builds': 'Queued an app build',
    // Connection checks change nothing.
    'POST /probe': null,
    'POST /storage/probe': null,
};
