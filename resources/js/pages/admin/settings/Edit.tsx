import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { SelectField, TextField } from '@/components/form-fields';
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
                        <SelectField
                            id="default_timezone"
                            label={t('Default timezone')}
                            disabled={!editable}
                            value={form.data.default_timezone}
                            onChange={(value) => form.setData('default_timezone', value)}
                            error={form.errors.default_timezone}
                            options={[
                                { value: 'UTC', label: 'UTC' },
                                { value: 'Asia/Shanghai', label: 'Asia/Shanghai' },
                                { value: 'America/New_York', label: 'America/New_York' },
                                { value: 'Europe/London', label: 'Europe/London' },
                            ]}
                        />
                        {editable ? (
                            <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                        ) : null}
                    </form>
                </CardContent>
            </Card>
        </Page>
    );
}
