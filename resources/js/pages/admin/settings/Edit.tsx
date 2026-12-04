import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';

type SettingsMap = {
    site_name: string;
    support_email: string;
    default_timezone: string;
};

export default function SettingsEdit({ settings }: { settings: SettingsMap }) {
    const t = useT();
    const can = useCan();
    const form = useForm({
        site_name: settings.site_name ?? '',
        support_email: settings.support_email ?? '',
        default_timezone: settings.default_timezone || 'UTC',
    });
    useUnsavedChanges(form.isDirty && !form.processing);
    const editable = can('settings.manage');

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put('/settings', { onSuccess: () => form.setDefaults() });
    }

    return (
        <Page title={t('Settings')}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('Workspace')}</CardTitle>
                    <CardDescription>{t('Basic settings for this tenant workspace.')}</CardDescription>
                </CardHeader>
                <CardContent>
                    <form className="max-w-xl space-y-4" onSubmit={submit}>
                        <TextField
                            id="site_name"
                            label={t('Site name')}
                            required
                            disabled={!editable}
                            value={form.data.site_name}
                            onChange={(e) => form.setData('site_name', e.target.value)}
                            error={form.errors.site_name}
                        />
                        <TextField
                            id="support_email"
                            label={t('Support email')}
                            type="email"
                            disabled={!editable}
                            value={form.data.support_email}
                            onChange={(e) => form.setData('support_email', e.target.value)}
                            error={form.errors.support_email}
                        />
                        <div className="space-y-2">
                            <label htmlFor="default_timezone" className="text-sm font-medium">
                                {t('Default timezone')}
                            </label>
                            <select
                                id="default_timezone"
                                disabled={!editable}
                                className="flex h-10 w-full rounded-md border border-zinc-200 bg-white px-3 text-sm disabled:opacity-60"
                                value={form.data.default_timezone}
                                onChange={(e) => form.setData('default_timezone', e.target.value)}
                            >
                                <option value="UTC">UTC</option>
                                <option value="Asia/Shanghai">Asia/Shanghai</option>
                                <option value="America/New_York">America/New_York</option>
                                <option value="Europe/London">Europe/London</option>
                            </select>
                            {form.errors.default_timezone ? (
                                <p role="alert" className="text-sm text-red-600">
                                    {t(form.errors.default_timezone)}
                                </p>
                            ) : null}
                        </div>
                        {editable ? (
                            <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                        ) : null}
                    </form>
                </CardContent>
            </Card>
        </Page>
    );
}
