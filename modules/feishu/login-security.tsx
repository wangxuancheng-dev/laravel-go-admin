import { useForm } from '@inertiajs/react';
import { useEffect, useState, type FormEvent } from 'react';

import { PasswordField, SelectField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';

type FeishuLogin = {
    region: 'feishu' | 'lark';
    app_id: string;
    has_secret: boolean;
    tenant_keys: string[];
};

export default function FeishuLoginForm({
    login,
    callbacks,
}: {
    login: FeishuLogin;
    callbacks: Record<FeishuLogin['region'], string>;
}) {
    const base = useBase();
    const t = useT();
    const [hasSecret, setHasSecret] = useState(login.has_secret);
    const form = useForm({
        region: login.region,
        app_id: login.app_id,
        app_secret: '',
        tenant_keys: login.tenant_keys.join(', '),
    });
    useUnsavedChanges(form.isDirty && !form.processing);

    useEffect(() => {
        setHasSecret(login.has_secret);
    }, [login.has_secret]);

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put(`${base}/login-security/feishu`, {
            preserveScroll: true,
            onSuccess: () => {
                if (form.data.app_secret.trim() !== '') setHasSecret(true);
                else if (form.data.app_id.trim() === '') setHasSecret(false);
                form.setData('app_secret', '');
                form.setDefaults();
            },
        });
    }

    return (
        <form className="mt-6 space-y-6" autoComplete="off" onSubmit={submit}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('Feishu login')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    <SelectField
                        id="feishu_login_region"
                        label={t('Region')}
                        value={form.data.region}
                        onChange={(value) => form.setData('region', value as FeishuLogin['region'])}
                        error={form.errors.region}
                        options={[
                            { value: 'feishu', label: t('Feishu') },
                            { value: 'lark', label: 'Lark' },
                        ]}
                    />
                    <TextField
                        id="feishu_login_app_id"
                        label={t('App ID')}
                        placeholder="cli_..."
                        autoComplete="off"
                        hint={t('Leave empty to turn Feishu login off.')}
                        value={form.data.app_id}
                        onChange={(e) => form.setData('app_id', e.target.value)}
                        error={form.errors.app_id}
                    />
                    <PasswordField
                        id="feishu_login_app_secret"
                        label={t('App secret')}
                        autoComplete="new-password"
                        saved={hasSecret}
                        hint={hasSecret ? t('Set. Leave empty to keep it.') : undefined}
                        value={form.data.app_secret}
                        onChange={(e) => form.setData('app_secret', e.target.value)}
                        error={form.errors.app_secret}
                    />
                    <TextField
                        id="feishu_login_tenant_keys"
                        label={t('Trusted organizations')}
                        placeholder="tenant_key, ..."
                        autoComplete="off"
                        hint={t(
                            "Tenant keys, comma-separated. Only these organizations' members can join by email; anyone else is shown their key when they try.",
                        )}
                        value={form.data.tenant_keys}
                        onChange={(e) => form.setData('tenant_keys', e.target.value)}
                        error={form.errors.tenant_keys}
                    />
                    <TextField
                        id="feishu_login_callback"
                        label={t('Redirect URL')}
                        hint={t("Add it to the app's security settings.")}
                        autoComplete="off"
                        readOnly
                        value={callbacks[form.data.region]}
                    />
                </CardContent>
            </Card>
            <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
        </form>
    );
}
