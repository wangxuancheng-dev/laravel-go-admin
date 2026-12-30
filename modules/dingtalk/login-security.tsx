import { useForm } from '@inertiajs/react';
import { useEffect, useState, type FormEvent } from 'react';

import { PasswordField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';

type DingTalkLogin = {
    client_id: string;
    has_secret: boolean;
    corp_ids: string[];
};

export default function DingTalkLoginForm({ login, callback }: { login: DingTalkLogin; callback: string }) {
    const base = useBase();
    const t = useT();
    const [hasSecret, setHasSecret] = useState(login.has_secret);
    const form = useForm({
        client_id: login.client_id,
        client_secret: '',
        corp_ids: login.corp_ids.join(', '),
    });
    useUnsavedChanges(form.isDirty && !form.processing);

    useEffect(() => {
        setHasSecret(login.has_secret);
    }, [login.has_secret]);

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put(`${base}/login-security/dingtalk`, {
            preserveScroll: true,
            onSuccess: () => {
                if (form.data.client_secret.trim() !== '') setHasSecret(true);
                else if (form.data.client_id.trim() === '') setHasSecret(false);
                form.setData('client_secret', '');
                form.setDefaults();
            },
        });
    }

    return (
        <form className="mt-6 space-y-6" autoComplete="off" onSubmit={submit}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('DingTalk login')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    <TextField
                        id="dingtalk_login_client_id"
                        label={t('Client ID')}
                        placeholder="ding..."
                        autoComplete="off"
                        hint={t('Leave empty to turn DingTalk login off.')}
                        value={form.data.client_id}
                        onChange={(e) => form.setData('client_id', e.target.value)}
                        error={form.errors.client_id}
                    />
                    <PasswordField
                        id="dingtalk_login_client_secret"
                        label={t('Client secret')}
                        autoComplete="new-password"
                        saved={hasSecret}
                        hint={hasSecret ? t('Set. Leave empty to keep it.') : undefined}
                        value={form.data.client_secret}
                        onChange={(e) => form.setData('client_secret', e.target.value)}
                        error={form.errors.client_secret}
                    />
                    <TextField
                        id="dingtalk_login_corp_ids"
                        label={t('Trusted organizations')}
                        placeholder="corpId, ..."
                        autoComplete="off"
                        hint={t(
                            "Corp IDs, comma-separated. Only these organizations' members can join by email; anyone else is shown their ID when they try.",
                        )}
                        value={form.data.corp_ids}
                        onChange={(e) => form.setData('corp_ids', e.target.value)}
                        error={form.errors.corp_ids}
                    />
                    <TextField
                        id="dingtalk_login_callback"
                        label={t('Redirect URL')}
                        hint={t("Add it to the app's security settings.")}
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
