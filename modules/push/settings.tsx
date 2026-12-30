import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { PasswordField, TextareaField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';

type Accounts = {
    apns_bundle_id: string;
    apns_team_id: string;
    apns_key_id: string;
    has_apns_key: boolean;
    fcm_project_id: string;
    has_fcm_account: boolean;
    jpush_app_key: string;
    has_jpush_secret: boolean;
};

export default function PushAccountsForm({ accounts }: { accounts: Accounts }) {
    const t = useT();
    const base = useBase();
    const editable = useCan()('settings.manage');
    const form = useForm({
        apns_bundle_id: accounts.apns_bundle_id,
        apns_team_id: accounts.apns_team_id,
        apns_key_id: accounts.apns_key_id,
        apns_private_key: '',
        fcm_project_id: accounts.fcm_project_id,
        fcm_private_key: '',
        jpush_app_key: accounts.jpush_app_key,
        jpush_secret: '',
    });
    useUnsavedChanges(form.isDirty && !form.processing);
    const keep = t('Set. Leave empty to keep it.');

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put(`${base}/settings/push`, {
            preserveScroll: true,
            onSuccess: () => {
                form.reset('apns_private_key', 'fcm_private_key', 'jpush_secret');
                form.setDefaults();
            },
        });
    }

    function field(name: 'apns_bundle_id' | 'apns_team_id' | 'apns_key_id' | 'fcm_project_id' | 'jpush_app_key') {
        return {
            id: `push_${name}`,
            autoComplete: 'off',
            disabled: !editable,
            value: form.data[name],
            onChange: (e: { target: { value: string } }) => form.setData(name, e.target.value),
            error: form.errors[name],
        };
    }

    return (
        <form className="mt-6 space-y-6" autoComplete="off" onSubmit={submit}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('App push')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    <p className="text-sm text-zinc-500 dark:text-zinc-400">
                        {t(
                            'Accounts for notifications to members on your own app. Fill in only the stores it is in; clear the first field to remove an account.',
                        )}
                    </p>
                    <p className="text-sm font-medium">{t('iOS (Apple APNs)')}</p>
                    <TextField label={t('Bundle ID')} placeholder="com.example.app" {...field('apns_bundle_id')} />
                    <div className="grid gap-4 sm:grid-cols-2">
                        <TextField label={t('Team ID')} {...field('apns_team_id')} />
                        <TextField label={t('Key ID')} {...field('apns_key_id')} />
                    </div>
                    <TextareaField
                        id="push_apns_key"
                        label={t('APNs key (.p8)')}
                        hint={accounts.has_apns_key ? keep : undefined}
                        rows={3}
                        spellCheck={false}
                        disabled={!editable}
                        value={form.data.apns_private_key}
                        onChange={(e) => form.setData('apns_private_key', e.target.value)}
                        error={form.errors.apns_private_key}
                    />
                    <p className="border-t border-zinc-200 pt-4 text-sm font-medium dark:border-zinc-800">
                        {t('Google Play (Firebase)')}
                    </p>
                    <TextField label={t('Project ID')} {...field('fcm_project_id')} />
                    <TextareaField
                        id="push_fcm_account"
                        label={t('Service account (JSON)')}
                        hint={accounts.has_fcm_account ? keep : undefined}
                        rows={3}
                        spellCheck={false}
                        disabled={!editable}
                        value={form.data.fcm_private_key}
                        onChange={(e) => form.setData('fcm_private_key', e.target.value)}
                        error={form.errors.fcm_private_key}
                    />
                    <p className="border-t border-zinc-200 pt-4 text-sm font-medium dark:border-zinc-800">
                        {t('Android in mainland China (JPush)')}
                    </p>
                    <TextField label="AppKey" {...field('jpush_app_key')} />
                    <PasswordField
                        id="push_jpush_secret"
                        label="Master Secret"
                        autoComplete="new-password"
                        saved={accounts.has_jpush_secret}
                        hint={accounts.has_jpush_secret ? keep : undefined}
                        disabled={!editable}
                        value={form.data.jpush_secret}
                        onChange={(e) => form.setData('jpush_secret', e.target.value)}
                        error={form.errors.jpush_secret}
                    />
                </CardContent>
            </Card>
            {editable ? (
                <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
            ) : null}
        </form>
    );
}
