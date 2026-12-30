import { useForm } from '@inertiajs/react';
import { useEffect, useState, type FormEvent } from 'react';

import { PasswordField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';

type WeComLogin = {
    corp_id: string;
    agent_id: string;
    has_secret: boolean;
};

export default function WeComLoginForm({ login, callback }: { login: WeComLogin; callback: string }) {
    const base = useBase();
    const t = useT();
    const [hasSecret, setHasSecret] = useState(login.has_secret);
    const form = useForm({
        corp_id: login.corp_id,
        agent_id: login.agent_id,
        secret: '',
    });
    useUnsavedChanges(form.isDirty && !form.processing);

    useEffect(() => {
        setHasSecret(login.has_secret);
    }, [login.has_secret]);

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put(`${base}/login-security/wecom`, {
            preserveScroll: true,
            onSuccess: () => {
                if (form.data.secret.trim() !== '') setHasSecret(true);
                else if (form.data.corp_id.trim() === '') setHasSecret(false);
                form.setData('secret', '');
                form.setDefaults();
            },
        });
    }

    return (
        <form className="mt-6 space-y-6" autoComplete="off" onSubmit={submit}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('WeCom login')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    <TextField
                        id="wecom_login_corp_id"
                        label={t('Corp ID')}
                        placeholder="ww..."
                        autoComplete="off"
                        hint={t('Leave empty to turn WeCom login off.')}
                        value={form.data.corp_id}
                        onChange={(e) => form.setData('corp_id', e.target.value)}
                        error={form.errors.corp_id}
                    />
                    <TextField
                        id="wecom_login_agent_id"
                        label={t('Agent ID')}
                        placeholder="1000002"
                        autoComplete="off"
                        value={form.data.agent_id}
                        onChange={(e) => form.setData('agent_id', e.target.value)}
                        error={form.errors.agent_id}
                    />
                    <PasswordField
                        id="wecom_login_secret"
                        label={t('App secret')}
                        autoComplete="new-password"
                        saved={hasSecret}
                        hint={hasSecret ? t('Set. Leave empty to keep it.') : undefined}
                        value={form.data.secret}
                        onChange={(e) => form.setData('secret', e.target.value)}
                        error={form.errors.secret}
                    />
                    <TextField
                        id="wecom_login_callback"
                        label={t('Redirect URL')}
                        hint={t("Add the host as the app's trusted domain and this URL as its callback.")}
                        autoComplete="off"
                        readOnly
                        value={callback}
                    />
                </CardContent>
            </Card>
            <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
        </form>
    );
}
