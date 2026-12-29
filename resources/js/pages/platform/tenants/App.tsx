import { Link, router, useForm } from '@inertiajs/react';
import { Fragment, type FormEvent } from 'react';

import { FieldError, TextareaField, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useUnsavedChanges } from '@/lib/form-guards';
import { formatBytes, useFormatDateTime, useT } from '@/lib/i18n';
import { usePollWhile } from '@/lib/poll';
import { useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

type App = { name: string; app_id: string; version: string; jpush_app_key: string; google_services: string | null };
type Build = {
    id: number;
    target: 'china' | 'google';
    version: string;
    build: number;
    status: 'queued' | 'running' | 'succeeded' | 'failed';
    error: string | null;
    size: number;
    created_at: string;
    downloadable: boolean;
};

const statuses = {
    queued: { label: 'Queued', variant: 'secondary' },
    running: { label: 'Running', variant: 'secondary' },
    succeeded: { label: 'Succeeded', variant: 'success' },
    failed: { label: 'Failed', variant: 'outline' },
} as const;

export default function TenantApp({
    tenant,
    app,
    has_signing_key,
    site,
    problem,
    builds,
    agent_online,
}: {
    /** Null with tenancy off: the site's own app. */
    tenant: { id: number; name: string } | null;
    app: App | null;
    has_signing_key: boolean;
    site: { url: string; privacy_url: string };
    problem: string;
    builds: Build[];
    agent_online: boolean;
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const { busy, run } = useVisitLock();
    const base = useBase();
    const path = tenant ? `${base}/tenants/${tenant.id}/app` : `${base}/app`;
    const form = useForm({
        name: app?.name ?? tenant?.name ?? '',
        app_id: app?.app_id ?? '',
        version: app?.version ?? '1.0.0',
        jpush_app_key: app?.jpush_app_key ?? '',
        google_services: app?.google_services ?? '',
    });
    useUnsavedChanges(form.isDirty);
    const active = (target: Build['target']) =>
        builds.some((b) => b.target === target && (b.status === 'queued' || b.status === 'running'));
    usePollWhile(active('china') || active('google'), ['builds', 'agent_online', 'has_signing_key']);

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put(path, { preserveScroll: true, onSuccess: () => form.setDefaults() });
    }

    function field(name: 'name' | 'app_id' | 'version' | 'jpush_app_key') {
        return {
            id: name,
            value: form.data[name],
            onChange: (e: { target: { value: string } }) => form.setData(name, e.target.value),
            error: form.errors[name],
        };
    }

    const targets = [
        { target: 'china', label: t('Build for stores in China (.apk)') },
        { target: 'google', label: t('Build for Google Play (.aab)') },
    ] as const;

    return (
        <Page
            title={t('Member app')}
            actions={
                tenant ? (
                    <Button asChild variant="outline">
                        <Link href={`${base}/tenants/${tenant.id}`}>{tenant.name}</Link>
                    </Button>
                ) : null
            }
        >
            <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)] xl:items-start">
                <form onSubmit={submit}>
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('App')}</CardTitle>
                        </CardHeader>
                        <CardContent className="space-y-4">
                            <TextField label={t('App name')} required maxLength={30} {...field('name')} />
                            <TextField
                                label={t('Package name')}
                                required
                                placeholder="com.example.shop"
                                hint={t("Can't be changed once the app is in a store.")}
                                {...field('app_id')}
                            />
                            <TextField label={t('Version')} required placeholder="1.0.0" {...field('version')} />
                            <TextField
                                label={t('JPush AppKey')}
                                hint={t("For push in the China build; the Master Secret goes in the site's Settings.")}
                                {...field('jpush_app_key')}
                            />
                            <TextareaField
                                id="google_services"
                                label="google-services.json"
                                hint={t('For push in the Google Play build.')}
                                rows={3}
                                spellCheck={false}
                                value={form.data.google_services}
                                onChange={(e) => form.setData('google_services', e.target.value)}
                                error={form.errors.google_services}
                            />
                            <dl className="space-y-1 text-sm">
                                <dt className="text-zinc-500 dark:text-zinc-400">{t('Site')}</dt>
                                <dd className="break-all">{site.url || '—'}</dd>
                                <dt className="text-zinc-500 dark:text-zinc-400">{t('Privacy policy')}</dt>
                                <dd className="break-all">{site.privacy_url || '—'}</dd>
                            </dl>
                            <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                        </CardContent>
                    </Card>
                </form>

                <Card className="min-w-0">
                    <CardHeader>
                        <CardTitle>{t('Builds')}</CardTitle>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        {problem ? (
                            <Alert variant="destructive">
                                <AlertDescription>{problem}</AlertDescription>
                            </Alert>
                        ) : null}
                        {agent_online || builds.some((b) => b.status === 'running') ? null : (
                            <Alert>
                                <AlertDescription>
                                    {t('The build computer is offline: builds wait until it is started.')}
                                </AlertDescription>
                            </Alert>
                        )}
                        <div className="flex flex-wrap gap-2">
                            {targets.map(({ target, label }) => (
                                <Button
                                    key={target}
                                    variant="outline"
                                    disabled={busy || !app || form.isDirty || problem !== '' || active(target)}
                                    title={!app || form.isDirty ? t('Save the app first.') : undefined}
                                    onClick={() =>
                                        run((opts) =>
                                            router.post(
                                                `${path}/builds`,
                                                { target },
                                                { ...opts, preserveScroll: true },
                                            ),
                                        )
                                    }
                                >
                                    {label}
                                </Button>
                            ))}
                        </div>
                        {has_signing_key ? (
                            <div className="flex flex-wrap items-center gap-3 rounded-md border border-zinc-200 p-3 text-sm dark:border-zinc-800">
                                <span className="min-w-0 flex-1">
                                    {t(
                                        'Keep a copy of the signing key somewhere else: without it the app can never be updated.',
                                    )}
                                </span>
                                <Button asChild size="sm" variant="outline">
                                    <a href={`${path}/signing-key`}>{t('Download signing key')}</a>
                                </Button>
                            </div>
                        ) : null}
                        {builds.length === 0 ? (
                            <p className="text-sm text-zinc-500 dark:text-zinc-400">{t('No builds yet.')}</p>
                        ) : (
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>{t('Version')}</TableHead>
                                        <TableHead>{t('Store')}</TableHead>
                                        <TableHead>{t('Status')}</TableHead>
                                        <TableHead>{t('Queued at')}</TableHead>
                                        <TableHead />
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {builds.map((build) => (
                                        <Fragment key={build.id}>
                                            <TableRow>
                                                <TableCell className="tabular-nums">
                                                    {build.version} ({build.build})
                                                </TableCell>
                                                <TableCell>
                                                    {build.target === 'google' ? 'Google Play' : t('Stores in China')}
                                                </TableCell>
                                                <TableCell>
                                                    <Badge variant={statuses[build.status].variant}>
                                                        {t(statuses[build.status].label)}
                                                    </Badge>
                                                </TableCell>
                                                <TableCell>{formatDateTime(build.created_at)}</TableCell>
                                                <TableCell className="text-right">
                                                    {build.downloadable ? (
                                                        <Button asChild size="sm" variant="outline">
                                                            <a href={`${base}/app-builds/${build.id}/package`}>
                                                                {t('Download')} ({formatBytes(build.size)})
                                                            </a>
                                                        </Button>
                                                    ) : null}
                                                </TableCell>
                                            </TableRow>
                                            {build.status === 'failed' ? (
                                                <TableRow>
                                                    <TableCell colSpan={5} className="whitespace-normal">
                                                        {build.error ? (
                                                            <details>
                                                                <summary className="cursor-pointer text-sm">
                                                                    {t('Why it failed')}
                                                                </summary>
                                                                <pre className="mt-2 max-h-80 overflow-auto text-xs whitespace-pre-wrap">
                                                                    {build.error}
                                                                </pre>
                                                            </details>
                                                        ) : (
                                                            <FieldError
                                                                message={t('The build computer stopped answering.')}
                                                            />
                                                        )}
                                                    </TableCell>
                                                </TableRow>
                                            ) : null}
                                        </Fragment>
                                    ))}
                                </TableBody>
                            </Table>
                        )}
                    </CardContent>
                </Card>
            </div>
        </Page>
    );
}
