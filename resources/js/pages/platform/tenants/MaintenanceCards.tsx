import { router } from '@inertiajs/react';
import { useState } from 'react';

import {
    buildDatabaseURL,
    DatabaseURLFields,
    emptyDatabaseConnection,
    type DatabaseConnection,
    type DatabaseDefaults,
} from '@/components/database-url-fields';
import { FieldError } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import type { TenantStorageSummary } from '@/types';

import type { TenantPage } from './tenant-page';

export function MaintenanceCard({ page }: { page: TenantPage }) {
    const t = useT();
    const { tenant, busy, locked, active, path, run, confirmThen, operate } = page;

    async function migrate() {
        await confirmThen(
            {
                title: t('Run migrations for "{name}"?', { name: tenant.name }),
                description: t('Pending schema changes are applied to its database. Take a backup first if unsure.'),
                confirmLabel: t('Run migrations'),
            },
            (opts) => operate('migrate', '', opts),
        );
    }

    return (
        <Card>
            <CardHeader>
                <CardTitle>{t('Maintenance')}</CardTitle>
                <CardDescription>
                    {active
                        ? t('An operation is running; actions unlock when it finishes.')
                        : t('Operations run on the queue, one at a time.')}
                </CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-2">
                <Button disabled={locked} onClick={migrate}>
                    {t('Run migrations')}
                </Button>
                <Button
                    variant="outline"
                    disabled={busy}
                    onClick={() => run((opts) => router.post(`${path}/probe`, {}, opts))}
                >
                    {t('Check database connection')}
                </Button>
                <Button variant="outline" disabled={locked} onClick={() => run((opts) => operate('backup', '', opts))}>
                    {t('Back up now')}
                </Button>
            </CardContent>
        </Card>
    );
}

export function DangerZoneCard({
    page,
    storage,
    databaseDefaults,
}: {
    page: TenantPage;
    storage: TenantStorageSummary;
    databaseDefaults?: DatabaseDefaults | null;
}) {
    const t = useT();
    const { tenant, busy, locked, path, confirmThen, operate } = page;
    const suspended = tenant.status === 'suspended';

    async function suspend() {
        await confirmThen(
            {
                title: t('Suspend "{name}"?', { name: tenant.name }),
                description: t('Its users lose access until you resume it. Queued jobs wait.'),
                confirmLabel: t('Suspend'),
                destructive: true,
            },
            (opts) => router.post(`${path}/suspension`, {}, opts),
        );
    }

    async function resume() {
        await confirmThen(
            {
                title: t('Resume "{name}"?', { name: tenant.name }),
                description: t('Its users can sign in again and queued jobs continue.'),
                confirmLabel: t('Resume'),
            },
            (opts) => router.delete(`${path}/suspension`, opts),
        );
    }

    async function destroy() {
        await confirmThen(
            {
                title: t('Delete "{name}"?', { name: tenant.name }),
                description: t(
                    "The tenant, its domains and its database are removed. A final backup is kept. The backup does not hold its member app's signing key: download that first, or the app can never be updated.",
                ),
                confirmLabel: t('Delete tenant'),
                destructive: true,
                requireText: tenant.code,
            },
            (opts) => operate('delete', '', opts),
        );
    }

    return (
        <Card className="border-red-200">
            <CardHeader>
                <CardTitle>{t('Danger zone')}</CardTitle>
                <CardDescription>
                    {suspended
                        ? t('Restore a backup from the list, resume, or delete the tenant.')
                        : t('Suspend the tenant to restore a backup or delete it.')}
                </CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-2">
                {suspended ? (
                    <>
                        <Button variant="outline" disabled={busy} onClick={resume}>
                            {t('Resume')}
                        </Button>
                        <Button variant="destructive" disabled={locked} onClick={destroy}>
                            {t('Delete tenant')}
                        </Button>
                        <MoveDatabase page={page} defaults={databaseDefaults} />
                        <StorageForm page={page} storage={storage} />
                    </>
                ) : (
                    <Button variant="destructive" disabled={busy || tenant.status !== 'ready'} onClick={suspend}>
                        {t('Suspend')}
                    </Button>
                )}
            </CardContent>
        </Card>
    );
}

function MoveDatabase({ page, defaults }: { page: TenantPage; defaults?: DatabaseDefaults | null }) {
    const t = useT();
    const { tenant, locked, path, confirmThen } = page;
    const [database, setDatabase] = useState<DatabaseConnection>(emptyDatabaseConnection);
    const [error, setError] = useState('');
    const databaseURL = buildDatabaseURL(database);
    useUnsavedChanges(databaseURL !== '');

    async function change() {
        await confirmThen(
            {
                title: t('Point "{name}" at another database?', { name: tenant.name }),
                description: t(
                    'The tenant serves from the new database once resumed. Its current database is left as it is.',
                ),
                confirmLabel: t('Change database'),
                destructive: true,
                requireText: tenant.code,
            },
            (opts) => router.put(`${path}/database`, { database_url: databaseURL }, opts),
            {
                onSuccess: () => {
                    setDatabase(emptyDatabaseConnection());
                    setError('');
                },
                onError: (errors) => setError(errors.database_url ?? ''),
            },
        );
    }

    return (
        <div className="mt-2 space-y-2 border-t border-zinc-100 pt-3 dark:border-zinc-800">
            <Label>{t('Move to another database')}</Label>
            <p className="text-xs text-zinc-500 dark:text-zinc-400">
                {t("For a failover or a moved database: it must already hold this tenant's schema.")}
            </p>
            <DatabaseURLFields
                idPrefix="move-database"
                value={database}
                onChange={setDatabase}
                defaults={defaults}
                allowDefault={false}
                disabled={locked}
                databasePlaceholder={tenant.code ? `tenant_${tenant.code}` : undefined}
                error={error}
            />
            <Button variant="outline" disabled={locked || !databaseURL} onClick={change}>
                {t('Change database')}
            </Button>
        </div>
    );
}

const emptyStorage = {
    endpoint: '',
    region: '',
    bucket: '',
    access_key: '',
    secret_key: '',
    url: '',
    path_style: true,
};

type StorageDraft = typeof emptyStorage;
type StorageText = Exclude<keyof StorageDraft, 'path_style'>;

const storageInputs: {
    field: StorageText;
    placeholder: string;
    secret?: boolean;
}[] = [
    { field: 'endpoint', placeholder: 'Endpoint (MinIO / R2)' },
    { field: 'region', placeholder: 'Region' },
    { field: 'bucket', placeholder: 'Bucket' },
    { field: 'access_key', placeholder: 'Access key', secret: true },
    { field: 'secret_key', placeholder: 'Secret key', secret: true },
    { field: 'url', placeholder: 'Public URL (optional)' },
];

function StorageForm({ page, storage }: { page: TenantPage; storage: TenantStorageSummary }) {
    const t = useT();
    const { tenant, locked, path, run, confirmThen, operate } = page;
    const [draft, setDraft] = useState(emptyStorage);
    const [error, setError] = useState('');
    const dirty = storageInputs.some(({ field }) => draft[field] !== '');
    const complete = Boolean(draft.bucket.trim() && draft.access_key.trim() && draft.secret_key.trim());
    useUnsavedChanges(dirty);

    const payload = () => ({
        ...Object.fromEntries(storageInputs.map(({ field }) => [field, draft[field].trim()])),
        path_style: draft.path_style,
    });

    function probe() {
        run((opts) => router.post(`${path}/storage/probe`, payload(), opts));
    }

    async function save() {
        await confirmThen(
            {
                title: t('Save storage for "{name}"?', { name: tenant.name }),
                description: t(
                    'Existing files stay on the shared disks until you run migrate storage. New uploads use this bucket once resumed.',
                ),
                confirmLabel: t('Save storage'),
                destructive: true,
                requireText: tenant.code,
            },
            (opts) => router.put(`${path}/storage`, payload(), opts),
            {
                onSuccess: () => {
                    setDraft(emptyStorage);
                    setError('');
                },
                onError: (errors) => setError(errors.bucket ?? errors.endpoint ?? ''),
            },
        );
    }

    async function clear() {
        await confirmThen(
            {
                title: t('Clear storage for "{name}"?', { name: tenant.name }),
                description: t(
                    'The tenant uses shared platform disks again. Objects in the tenant bucket are left as they are.',
                ),
                confirmLabel: t('Clear storage'),
                destructive: true,
                requireText: tenant.code,
            },
            (opts) => router.delete(`${path}/storage`, opts),
        );
    }

    async function migrate() {
        await confirmThen(
            {
                title: t('Copy shared-disk files for "{name}" onto its bucket?', { name: tenant.name }),
                description: t(
                    'Objects under tenants/{id}/ on the shared disks are copied onto the tenant bucket. Shared copies are left in place.',
                ),
                confirmLabel: t('Migrate storage'),
                requireText: tenant.code,
            },
            (opts) => operate('migrate_storage', '', opts),
        );
    }

    return (
        <form
            className="mt-2 space-y-2 border-t border-zinc-100 pt-3 dark:border-zinc-800"
            autoComplete="off"
            onSubmit={(e) => e.preventDefault()}
        >
            <Label>{t('Tenant file storage')}</Label>
            <p className="text-xs text-zinc-500 dark:text-zinc-400">
                {storage.configured
                    ? t('S3-compatible bucket for this tenant (MinIO, R2, AWS).')
                    : t('Uses shared platform disks until a bucket is saved.')}
            </p>
            {storageInputs.map(({ field, placeholder, secret }) => (
                <Input
                    key={field}
                    type={field === 'secret_key' ? 'password' : undefined}
                    className="font-mono text-xs"
                    placeholder={t(placeholder)}
                    name={`tenant-storage-${field.replace('_', '-')}`}
                    autoComplete={field === 'secret_key' ? 'new-password' : 'off'}
                    {...(secret ? { 'data-1p-ignore': true, 'data-lpignore': 'true' } : {})}
                    aria-invalid={field === 'bucket' && error ? true : undefined}
                    value={draft[field]}
                    disabled={locked}
                    onChange={(e) => setDraft((current) => ({ ...current, [field]: e.target.value }))}
                />
            ))}
            <label className="flex items-center gap-2 text-xs text-zinc-600 dark:text-zinc-300">
                <input
                    type="checkbox"
                    checked={draft.path_style}
                    disabled={locked}
                    onChange={(e) => setDraft((current) => ({ ...current, path_style: e.target.checked }))}
                />
                {t('Path-style endpoint (MinIO)')}
            </label>
            <FieldError message={error} />
            <div className="flex flex-wrap gap-2">
                <Button type="button" variant="outline" disabled={locked || !complete} onClick={probe}>
                    {t('Probe storage')}
                </Button>
                <Button type="button" variant="outline" disabled={locked || !complete} onClick={save}>
                    {t('Save storage')}
                </Button>
                {storage.configured ? (
                    <>
                        <Button type="button" variant="outline" disabled={locked} onClick={migrate}>
                            {t('Migrate storage')}
                        </Button>
                        <Button type="button" variant="destructive" disabled={locked} onClick={clear}>
                            {t('Clear storage')}
                        </Button>
                    </>
                ) : null}
            </div>
        </form>
    );
}
