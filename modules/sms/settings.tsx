import { router, useForm } from '@inertiajs/react';
import { useEffect, useState, type FormEvent } from 'react';

import { PasswordField, SelectField, SwitchField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';

type AlertPhone = { alert: string; phone: string };

type SmsAlerts = {
    phone: string;
    alerts: AlertPhone[];
};

type SmsGateway = {
    driver: string;
    sign_name: string;
    code_template: string;
    alert_template: string;
    default_country: string;
    login: boolean;
    password_reset: boolean;
    aliyun_access_key_id: string;
    has_aliyun_secret: boolean;
    aliyun_endpoint: string;
    tencent_secret_id: string;
    has_tencent_secret_key: boolean;
    tencent_sdk_app_id: string;
    tencent_region: string;
    tencent_endpoint: string;
    twilio_account_sid: string;
    has_twilio_auth_token: boolean;
    twilio_from: string;
    twilio_endpoint: string;
};

export default function SmsSettingsForm({ alerts, gateway }: { alerts?: SmsAlerts; gateway?: SmsGateway }) {
    return (
        <>
            {gateway ? <GatewayForm gateway={gateway} /> : null}
            {alerts ? <AlertForm alerts={alerts} /> : null}
        </>
    );
}

function AlertForm({ alerts }: { alerts: SmsAlerts }) {
    const t = useT();
    const base = useBase();
    const editable = useCan()('settings.manage');
    const form = useForm({
        phone: alerts.phone,
        alerts: alerts.alerts.map(({ alert, phone }) => ({ alert, phone })),
    });
    useUnsavedChanges(form.isDirty && !form.processing);
    const errors = form.errors as Record<string, string | undefined>;
    const saved = alerts.phone !== '' || alerts.alerts.some((alert) => alert.phone !== '');
    const [testing, setTesting] = useState(false);

    function setAlertPhone(index: number, phone: string) {
        form.setData(
            'alerts',
            form.data.alerts.map((alert, i) => (i === index ? { ...alert, phone } : alert)),
        );
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put(`${base}/settings/sms`, { preserveScroll: true, onSuccess: () => form.setDefaults() });
    }

    function sendTest() {
        setTesting(true);
        router.post(`${base}/settings/sms/test`, {}, { preserveScroll: true, onFinish: () => setTesting(false) });
    }

    return (
        <form className="mt-6 space-y-6" autoComplete="off" onSubmit={submit}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('SMS alerts')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    <TextField
                        id="sms_alert_phone"
                        label={t('Alert phone number')}
                        type="tel"
                        placeholder="+86 138 0013 8000"
                        hint={t('Empty turns SMS alerts off.')}
                        disabled={!editable}
                        value={form.data.phone}
                        onChange={(event) => form.setData('phone', event.target.value)}
                        error={form.errors.phone}
                    />
                    {form.data.alerts.length > 0 ? (
                        <div className="space-y-4 border-t border-zinc-200 pt-4 dark:border-zinc-800">
                            <div>
                                <p className="text-sm font-medium">{t('Per alert type')}</p>
                                <p className="text-sm text-zinc-500 dark:text-zinc-400">
                                    {t('Leave empty to use the number above.')}
                                </p>
                            </div>
                            {form.data.alerts.map((alert, index) => (
                                <TextField
                                    key={alert.alert}
                                    id={`sms_alert_phone_${alert.alert}`}
                                    label={t(alert.alert)}
                                    type="tel"
                                    placeholder="+86 138 0013 8000"
                                    disabled={!editable}
                                    value={alert.phone}
                                    onChange={(event) => setAlertPhone(index, event.target.value)}
                                    error={errors[`alerts.${index}.phone`]}
                                />
                            ))}
                        </div>
                    ) : null}
                </CardContent>
            </Card>
            {editable ? (
                <div className="flex gap-2">
                    <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                    {saved ? (
                        <Button type="button" variant="outline" disabled={testing || form.isDirty} onClick={sendTest}>
                            {testing ? t('Sending...') : t('Send test message')}
                        </Button>
                    ) : null}
                </div>
            ) : null}
        </form>
    );
}

function GatewayForm({ gateway }: { gateway: SmsGateway }) {
    const t = useT();
    const base = useBase();
    const editable = useCan()('security.manage');
    const [hasAliyunSecret, setHasAliyunSecret] = useState(gateway.has_aliyun_secret);
    const [hasTencentSecretKey, setHasTencentSecretKey] = useState(gateway.has_tencent_secret_key);
    const [hasTwilioAuthToken, setHasTwilioAuthToken] = useState(gateway.has_twilio_auth_token);
    const form = useForm({
        driver: gateway.driver,
        sign_name: gateway.sign_name,
        code_template: gateway.code_template,
        alert_template: gateway.alert_template,
        default_country: gateway.default_country || '86',
        login: gateway.login,
        password_reset: gateway.password_reset,
        aliyun_access_key_id: gateway.aliyun_access_key_id,
        aliyun_access_key_secret: '',
        aliyun_endpoint: gateway.aliyun_endpoint,
        tencent_secret_id: gateway.tencent_secret_id,
        tencent_secret_key: '',
        tencent_sdk_app_id: gateway.tencent_sdk_app_id,
        tencent_region: gateway.tencent_region,
        tencent_endpoint: gateway.tencent_endpoint,
        twilio_account_sid: gateway.twilio_account_sid,
        twilio_auth_token: '',
        twilio_from: gateway.twilio_from,
        twilio_endpoint: gateway.twilio_endpoint,
    });
    useUnsavedChanges(form.isDirty && !form.processing);

    useEffect(() => {
        setHasAliyunSecret(gateway.has_aliyun_secret);
        setHasTencentSecretKey(gateway.has_tencent_secret_key);
        setHasTwilioAuthToken(gateway.has_twilio_auth_token);
    }, [gateway.has_aliyun_secret, gateway.has_tencent_secret_key, gateway.has_twilio_auth_token]);

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put(`${base}/settings/sms-gateway`, {
            preserveScroll: true,
            onSuccess: () => {
                if (form.data.aliyun_access_key_secret.trim() !== '') setHasAliyunSecret(true);
                if (form.data.tencent_secret_key.trim() !== '') setHasTencentSecretKey(true);
                if (form.data.twilio_auth_token.trim() !== '') setHasTwilioAuthToken(true);
                form.setData((data) => ({
                    ...data,
                    aliyun_access_key_secret: '',
                    tencent_secret_key: '',
                    twilio_auth_token: '',
                }));
                form.setDefaults();
            },
        });
    }

    const driver = form.data.driver;

    return (
        <form className="mt-6 space-y-6" autoComplete="off" onSubmit={submit}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('SMS gateway')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    <SelectField
                        id="sms_driver"
                        label={t('Driver')}
                        disabled={!editable}
                        value={form.data.driver}
                        onChange={(value) => form.setData('driver', value)}
                        error={form.errors.driver}
                        allowEmpty
                        emptyLabel={t('Off')}
                        options={[
                            { value: 'aliyun', label: 'Aliyun' },
                            { value: 'tencent', label: 'Tencent Cloud' },
                            { value: 'twilio', label: 'Twilio' },
                        ]}
                    />
                    {driver !== '' && driver !== 'twilio' ? (
                        <TextField
                            id="sms_sign_name"
                            label={t('Sign name')}
                            disabled={!editable}
                            value={form.data.sign_name}
                            onChange={(e) => form.setData('sign_name', e.target.value)}
                            error={form.errors.sign_name}
                        />
                    ) : null}
                    {driver !== '' ? (
                        <>
                            <TextField
                                id="sms_template_code"
                                label={t('Code template')}
                                hint={
                                    driver === 'twilio'
                                        ? t('Text with {code}, or leave empty for the default.')
                                        : undefined
                                }
                                disabled={!editable}
                                value={form.data.code_template}
                                onChange={(e) => form.setData('code_template', e.target.value)}
                                error={form.errors.code_template}
                            />
                            <TextField
                                id="sms_template_alert"
                                label={t('Alert template')}
                                hint={
                                    driver === 'twilio'
                                        ? t('Text with {title} and {body}, or leave empty for the default.')
                                        : undefined
                                }
                                disabled={!editable}
                                value={form.data.alert_template}
                                onChange={(e) => form.setData('alert_template', e.target.value)}
                                error={form.errors.alert_template}
                            />
                            <TextField
                                id="sms_default_country"
                                label={t('Default country code')}
                                disabled={!editable}
                                value={form.data.default_country}
                                onChange={(e) => form.setData('default_country', e.target.value)}
                                error={form.errors.default_country}
                            />
                            <SwitchField
                                id="sms_login"
                                label={t('Sign in with SMS code')}
                                disabled={!editable}
                                checked={form.data.login}
                                onCheckedChange={(checked) => form.setData('login', checked)}
                            />
                            <SwitchField
                                id="sms_password_reset"
                                label={t('Reset password with SMS code')}
                                disabled={!editable}
                                checked={form.data.password_reset}
                                onCheckedChange={(checked) => form.setData('password_reset', checked)}
                            />
                        </>
                    ) : null}
                    {driver === 'aliyun' ? (
                        <>
                            <TextField
                                id="sms_aliyun_key_id"
                                label={t('Access key ID')}
                                disabled={!editable}
                                value={form.data.aliyun_access_key_id}
                                onChange={(e) => form.setData('aliyun_access_key_id', e.target.value)}
                                error={form.errors.aliyun_access_key_id}
                            />
                            <PasswordField
                                id="sms_aliyun_secret"
                                label={t('Access key secret')}
                                autoComplete="new-password"
                                saved={hasAliyunSecret}
                                hint={hasAliyunSecret ? t('Set. Leave empty to keep it.') : undefined}
                                disabled={!editable}
                                value={form.data.aliyun_access_key_secret}
                                onChange={(e) => form.setData('aliyun_access_key_secret', e.target.value)}
                                error={form.errors.aliyun_access_key_secret}
                            />
                            <TextField
                                id="sms_aliyun_endpoint"
                                label={t('Endpoint')}
                                placeholder="https://dysmsapi.aliyuncs.com"
                                disabled={!editable}
                                value={form.data.aliyun_endpoint}
                                onChange={(e) => form.setData('aliyun_endpoint', e.target.value)}
                                error={form.errors.aliyun_endpoint}
                            />
                        </>
                    ) : null}
                    {driver === 'tencent' ? (
                        <>
                            <TextField
                                id="sms_tencent_secret_id"
                                label={t('Secret ID')}
                                disabled={!editable}
                                value={form.data.tencent_secret_id}
                                onChange={(e) => form.setData('tencent_secret_id', e.target.value)}
                                error={form.errors.tencent_secret_id}
                            />
                            <PasswordField
                                id="sms_tencent_secret_key"
                                label={t('Secret key')}
                                autoComplete="new-password"
                                saved={hasTencentSecretKey}
                                hint={hasTencentSecretKey ? t('Set. Leave empty to keep it.') : undefined}
                                disabled={!editable}
                                value={form.data.tencent_secret_key}
                                onChange={(e) => form.setData('tencent_secret_key', e.target.value)}
                                error={form.errors.tencent_secret_key}
                            />
                            <TextField
                                id="sms_tencent_app_id"
                                label={t('SDK app ID')}
                                disabled={!editable}
                                value={form.data.tencent_sdk_app_id}
                                onChange={(e) => form.setData('tencent_sdk_app_id', e.target.value)}
                                error={form.errors.tencent_sdk_app_id}
                            />
                            <TextField
                                id="sms_tencent_region"
                                label={t('Region')}
                                placeholder="ap-guangzhou"
                                disabled={!editable}
                                value={form.data.tencent_region}
                                onChange={(e) => form.setData('tencent_region', e.target.value)}
                                error={form.errors.tencent_region}
                            />
                            <TextField
                                id="sms_tencent_endpoint"
                                label={t('Endpoint')}
                                placeholder="https://sms.tencentcloudapi.com"
                                disabled={!editable}
                                value={form.data.tencent_endpoint}
                                onChange={(e) => form.setData('tencent_endpoint', e.target.value)}
                                error={form.errors.tencent_endpoint}
                            />
                        </>
                    ) : null}
                    {driver === 'twilio' ? (
                        <>
                            <TextField
                                id="sms_twilio_sid"
                                label={t('Account SID')}
                                disabled={!editable}
                                value={form.data.twilio_account_sid}
                                onChange={(e) => form.setData('twilio_account_sid', e.target.value)}
                                error={form.errors.twilio_account_sid}
                            />
                            <PasswordField
                                id="sms_twilio_token"
                                label={t('Auth token')}
                                autoComplete="new-password"
                                saved={hasTwilioAuthToken}
                                hint={hasTwilioAuthToken ? t('Set. Leave empty to keep it.') : undefined}
                                disabled={!editable}
                                value={form.data.twilio_auth_token}
                                onChange={(e) => form.setData('twilio_auth_token', e.target.value)}
                                error={form.errors.twilio_auth_token}
                            />
                            <TextField
                                id="sms_twilio_from"
                                label={t('From number')}
                                placeholder="+15005550006"
                                disabled={!editable}
                                value={form.data.twilio_from}
                                onChange={(e) => form.setData('twilio_from', e.target.value)}
                                error={form.errors.twilio_from}
                            />
                            <TextField
                                id="sms_twilio_endpoint"
                                label={t('Endpoint')}
                                placeholder="https://api.twilio.com"
                                disabled={!editable}
                                value={form.data.twilio_endpoint}
                                onChange={(e) => form.setData('twilio_endpoint', e.target.value)}
                                error={form.errors.twilio_endpoint}
                            />
                        </>
                    ) : null}
                </CardContent>
            </Card>
            {editable ? (
                <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
            ) : null}
        </form>
    );
}
