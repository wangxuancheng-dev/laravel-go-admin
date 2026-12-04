import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { TextareaField, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';

export default function TenantForm() {
    const t = useT();
    const form = useForm({
        code: '',
        name: '',
        domains: '',
        database_url: '',
        admin_name: '',
        admin_email: '',
        admin_password: '',
    });
    useUnsavedChanges(form.isDirty && !form.processing);

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            domains: data.domains
                .split(/[\n,]+/)
                .map((domain) => domain.trim().toLowerCase())
                .filter(Boolean),
        }));
        form.post('/platform/tenants');
    }

    // The server reports each bad domain as domains.0, domains.1, …; show the first.
    const domainError = Object.entries(form.errors).find(([field]) => field.startsWith('domains'))?.[1];

    return (
        <Page title={t('New tenant')}>
            <form className="max-w-2xl space-y-6" onSubmit={submit}>
                <Card>
                    <CardHeader>
                        <CardTitle>{t('Tenant')}</CardTitle>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        <TextField
                            id="code"
                            label={t('Code (subdomain, lowercase letters, numbers and dashes)')}
                            required
                            value={form.data.code}
                            onChange={(e) => form.setData('code', e.target.value)}
                            error={form.errors.code}
                        />
                        <TextField
                            id="name"
                            label={t('Name')}
                            required
                            value={form.data.name}
                            onChange={(e) => form.setData('name', e.target.value)}
                            error={form.errors.name}
                        />
                        <TextareaField
                            id="domains"
                            label={t('Custom domains (optional, one per line)')}
                            value={form.data.domains}
                            onChange={(e) => form.setData('domains', e.target.value)}
                            error={domainError}
                        />
                        <TextField
                            id="database_url"
                            label={t('Database URL (optional, defaults to a SQLite file)')}
                            type="password"
                            autoComplete="off"
                            placeholder="postgres://user:password@host:5432/tenant"
                            value={form.data.database_url}
                            onChange={(e) => form.setData('database_url', e.target.value)}
                            error={form.errors.database_url}
                        />
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle>{t('First administrator')}</CardTitle>
                        <CardDescription>{t('Signs in to the tenant console with the admin role.')}</CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        <TextField
                            id="admin_name"
                            label={t('Name')}
                            required
                            value={form.data.admin_name}
                            onChange={(e) => form.setData('admin_name', e.target.value)}
                            error={form.errors.admin_name}
                        />
                        <TextField
                            id="admin_email"
                            label={t('Email')}
                            type="email"
                            required
                            value={form.data.admin_email}
                            onChange={(e) => form.setData('admin_email', e.target.value)}
                            error={form.errors.admin_email}
                        />
                        <TextField
                            id="admin_password"
                            label={t('Password')}
                            type="password"
                            autoComplete="new-password"
                            hint={t('At least 8 characters with upper, lower, and a number.')}
                            required
                            value={form.data.admin_password}
                            onChange={(e) => form.setData('admin_password', e.target.value)}
                            error={form.errors.admin_password}
                        />
                    </CardContent>
                </Card>

                <div className="flex gap-2">
                    <Button disabled={form.processing}>
                        {form.processing ? t('Provisioning...') : t('Create tenant')}
                    </Button>
                    <Button asChild variant="outline">
                        <Link href="/platform/tenants">{t('Cancel')}</Link>
                    </Button>
                </div>
            </form>
        </Page>
    );
}
