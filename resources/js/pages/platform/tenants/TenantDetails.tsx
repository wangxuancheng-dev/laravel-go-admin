import { router } from '@inertiajs/react';
import { ExternalLink } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';

import { DomainPurposeSelect } from '@/components/domain-purpose';
import { MultiComboboxField, TextareaField, TextField } from '@/components/form-fields';
import { TenantMigrationBadge } from '@/components/tenant-migration-badge';
import { TenantStatusBadge } from '@/components/tenant-status-badge';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { lastLocalDay, useTimezone } from '@/lib/timezone';
import { planName } from '@/lib/utils';
import type { Plan, Tenant, TenantStorageSummary } from '@/types';

import type { TenantPage } from './tenant-page';

export function TenantDetails({
    page,
    manage,
    plans,
    databaseURL,
    storage,
    pendingMigrations,
    stripeURL,
    allTags,
}: {
    page: TenantPage;
    manage: boolean;
    plans: Plan[];
    databaseURL: string;
    storage: TenantStorageSummary;
    pendingMigrations?: string[];
    stripeURL?: string;
    allTags?: string[];
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const timezone = useTimezone();
    const { tenant } = page;
    const tags = (tenant.tags ?? []).map((tag) => tag.tag);
    const domains = tenant.domains ?? [];

    return (
        <Card>
            <CardHeader>
                <CardTitle>{t('Tenant details')}</CardTitle>
            </CardHeader>
            <CardContent className="space-y-4">
                <dl className="space-y-3 text-sm">
                    <Detail label={t('Code')}>
                        <span className="font-mono">{tenant.code}</span>
                    </Detail>
                    <Detail label={t('Status')}>
                        <TenantStatusBadge status={tenant.status} />
                    </Detail>
                    <Detail label={t('Schema')}>
                        <TenantMigrationBadge status={tenant.migration_status} />
                    </Detail>
                    <Detail label={t('Plan')}>{t(planName(plans, tenant.plan))}</Detail>
                    {stripeURL ? (
                        <Detail label={t('Stripe customer')}>
                            <a
                                href={stripeURL}
                                target="_blank"
                                rel="noreferrer"
                                className="inline-flex items-center gap-1 font-mono text-xs underline-offset-4 hover:underline"
                            >
                                {tenant.stripe_customer_id}
                                <ExternalLink aria-hidden className="h-3 w-3" />
                            </a>
                        </Detail>
                    ) : null}
                    {tenant.trial_ends_at ? (
                        <Detail label={t('Trial ends')}>{lastLocalDay(timezone, tenant.trial_ends_at)}</Detail>
                    ) : null}
                    {tenant.plan_expires_at ? (
                        <Detail label={t('Plan expires')}>{lastLocalDay(timezone, tenant.plan_expires_at)}</Detail>
                    ) : null}
                    {tags.length > 0 ? (
                        <Detail label={t('Tags')}>
                            <span className="flex flex-wrap gap-1">
                                {tags.map((tag) => (
                                    <Badge key={tag} variant="secondary">
                                        {tag}
                                    </Badge>
                                ))}
                            </span>
                        </Detail>
                    ) : null}
                    {domains.length > 0 ? (
                        <Detail label={t('Custom domains')}>
                            <div className="space-y-1.5">
                                {domains.map((d) => (
                                    <div key={d.id} className="flex flex-wrap items-center gap-2">
                                        <span className="font-mono text-xs">{d.host}</span>
                                        {d.is_primary && <Badge variant="secondary">{t('Primary')}</Badge>}
                                        <Badge variant={d.status === 'verified' ? 'default' : 'outline'}>
                                            {d.status === 'verified' ? t('Verified') : t('Pending')}
                                        </Badge>
                                        {d.status === 'verified' && (
                                            <DomainPurposeSelect
                                                domain={d}
                                                url={`${page.path}/domains/${d.id}`}
                                                disabled={!manage}
                                            />
                                        )}
                                        {d.status !== 'verified' && manage && (
                                            <Button
                                                size="sm"
                                                variant="outline"
                                                className="h-6 px-2 text-xs"
                                                onClick={() =>
                                                    router.post(
                                                        `${page.path}/domains/${d.id}/verify`,
                                                        {},
                                                        { preserveScroll: true },
                                                    )
                                                }
                                            >
                                                {t('Verify DNS')}
                                            </Button>
                                        )}
                                    </div>
                                ))}
                            </div>
                        </Detail>
                    ) : null}
                    {tenant.notes ? (
                        <Detail label={t('Notes')}>
                            <span className="whitespace-pre-wrap">{tenant.notes}</span>
                        </Detail>
                    ) : null}
                    <Detail label={t('Database')}>
                        <span className="font-mono text-xs">{databaseURL}</span>
                    </Detail>
                    <Detail label={t('File storage')}>
                        {storage.configured ? (
                            <span className="font-mono text-xs">
                                {storage.bucket}
                                {storage.endpoint ? ` @ ${storage.endpoint}` : ''}
                            </span>
                        ) : (
                            t('Shared platform disks')
                        )}
                    </Detail>
                    <Detail label={t('Last migrated')}>{formatDateTime(tenant.migrated_at)}</Detail>
                    {pendingMigrations && pendingMigrations.length > 0 ? (
                        <Detail label={t('Pending migrations')}>
                            <ul className="space-y-1 font-mono text-xs">
                                {pendingMigrations.map((name) => (
                                    <li key={name}>{name}</li>
                                ))}
                            </ul>
                        </Detail>
                    ) : tenant.migration_status === 'current' ? (
                        <Detail label={t('Pending migrations')}>{t('Migrations are up to date.')}</Detail>
                    ) : null}
                    <Detail label={t('Created')}>{formatDateTime(tenant.created_at)}</Detail>
                </dl>
                {manage ? <ProfileForm page={page} allTags={allTags} /> : null}
            </CardContent>
        </Card>
    );
}

function Detail({ label, children }: { label: string; children: ReactNode }) {
    return (
        <div className="grid gap-1 sm:grid-cols-[9rem_1fr]">
            <dt className="font-medium text-zinc-500 dark:text-zinc-400">{label}</dt>
            <dd className="break-all">{children}</dd>
        </div>
    );
}

type Profile = { name: string; domains: string; notes: string; tags: string[] };

function savedProfile(tenant: Tenant): Profile {
    return {
        name: tenant.name,
        domains: (tenant.domains ?? []).map((d) => d.host).join('\n'),
        notes: tenant.notes ?? '',
        tags: (tenant.tags ?? []).map((tag) => tag.tag),
    };
}

function domainLines(domains: string) {
    return domains
        .split('\n')
        .map((line) => line.trim().toLowerCase())
        .filter(Boolean);
}

function ProfileForm({ page, allTags }: { page: TenantPage; allTags?: string[] }) {
    const t = useT();
    const { tenant, busy, path, run } = page;
    const saved = savedProfile(tenant);
    const savedKey = JSON.stringify(saved);
    const [draft, setDraft] = useState(saved);
    const [errors, setErrors] = useState<Record<string, string>>({});
    // Polling hands back fresh arrays; reset only when the saved values change.
    useEffect(() => {
        setDraft(JSON.parse(savedKey) as Profile);
    }, [savedKey]);

    const changed =
        draft.name !== saved.name ||
        draft.domains.trim() !== saved.domains ||
        draft.notes.trim() !== saved.notes ||
        draft.tags.join('\n') !== saved.tags.join('\n');
    useUnsavedChanges(changed);

    const set = (patch: Partial<Profile>) => setDraft((current) => ({ ...current, ...patch }));
    const domainError = errors.domains ?? Object.entries(errors).find(([key]) => key.startsWith('domains.'))?.[1];

    function save() {
        run(
            (opts) =>
                router.put(
                    path,
                    {
                        name: draft.name.trim(),
                        domains: domainLines(draft.domains),
                        notes: draft.notes.trim(),
                        tags: draft.tags,
                    },
                    opts,
                ),
            { onSuccess: () => setErrors({}), onError: setErrors },
        );
    }

    return (
        <div className="space-y-3 border-t border-zinc-100 pt-4 dark:border-zinc-800">
            <TextField
                id="tenant-name"
                label={t('Name')}
                value={draft.name}
                disabled={busy}
                error={errors.name}
                onChange={(e) => set({ name: e.target.value })}
            />
            <TextareaField
                id="tenant-domains"
                label={t('Domains')}
                className="min-h-24 font-mono"
                value={draft.domains}
                disabled={busy}
                error={domainError}
                onChange={(e) => set({ domains: e.target.value })}
                placeholder={t('Custom domains (optional, one per line)')}
            />
            <MultiComboboxField
                id="tenant-tags"
                label={t('Tags')}
                creatable
                disabled={busy}
                placeholder={t('Such as vip or migrating')}
                options={[...new Set([...(allTags ?? []), ...draft.tags])].map((tag) => ({ value: tag, label: tag }))}
                value={draft.tags}
                onChange={(tags) => set({ tags })}
            />
            <TextareaField
                id="tenant-notes"
                label={t('Internal notes')}
                className="min-h-24"
                value={draft.notes}
                disabled={busy}
                maxLength={5000}
                error={errors.notes}
                onChange={(e) => set({ notes: e.target.value })}
                placeholder={t('Only platform operators see these notes.')}
            />
            <Button size="sm" disabled={busy || !draft.name.trim() || !changed} onClick={save}>
                {t('Save profile')}
            </Button>
        </div>
    );
}
