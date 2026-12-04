import { useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { SelectField, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';
import type { SharedProps } from '@/types';

type SettingsMap = {
    site_name: string;
    support_email: string;
    default_timezone: string;
};

const timezoneOptions = [
    { value: 'UTC', label: 'UTC' },
    { value: 'Asia/Shanghai', label: 'Asia/Shanghai' },
] as const;

function coerceTimezone(value?: string) {
    return timezoneOptions.some((option) => option.value === value) ? value! : 'UTC';
}

export default function SettingsEdit({ settings }: { settings: SettingsMap }) {
    const t = useT();
    const can = useCan();
    const { props } = usePage<SharedProps>();
    // Empty DB value falls back to the shared console name (APP_NAME) so the form matches the shell.
    const form = useForm({
        site_name: settings.site_name || props.name || '',
        support_email: settings.support_email ?? '',
        default_timezone: coerceTimezone(settings.default_timezone),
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
            <form className="space-y-6" onSubmit={submit}>
                <Card>
                    <CardHeader>
                        <CardTitle>{t('Branding')}</CardTitle>
                    </CardHeader>
                    <CardContent className="max-w-xl space-y-4">
                        <TextField
                            id="site_name"
                            label={t('Site name')}
                            required
                            disabled={!editable}
                            value={form.data.site_name}
                            onChange={(e) => form.setData('site_name', e.target.value)}
                            error={form.errors.site_name}
                        />
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle>{t('Workspace')}</CardTitle>
                    </CardHeader>
                    <CardContent className="max-w-xl space-y-4">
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
                            options={[...timezoneOptions]}
                        />
                    </CardContent>
                </Card>

                {editable ? (
                    <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                ) : null}
            </form>
        </Page>
    );
}
