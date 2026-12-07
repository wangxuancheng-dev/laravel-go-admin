import { router, useForm, usePage } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { SelectField, SwitchField, TextField } from '@/components/form-fields';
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

type MailServer = {
    host: string;
    port: number;
    encryption: 'tls' | 'starttls';
    username: string;
    has_password: boolean;
    from_address: string;
    from_name: string;
    last_error: string;
};

type FeishuBot = {
    webhook: string;
    has_secret: boolean;
};

type Watermark = {
    text: string;
    position: 'bottom-right' | 'tiled';
    opacity: number;
    viewer: boolean;
};

export default function SettingsEdit({
    settings,
    watermark,
    watermark_enabled: watermarkEnabled,
    feishu_bot: feishuBot,
    mail_server: mailServer,
    mail_server_enabled: mailServerEnabled,
}: {
    settings: SettingsMap;
    watermark: Watermark;
    watermark_enabled: boolean;
    feishu_bot: FeishuBot;
    mail_server: MailServer;
    mail_server_enabled: boolean;
}) {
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

            {watermarkEnabled ? <WatermarkForm watermark={watermark} editable={editable} /> : null}

            {mailServerEnabled ? (
                <MailServerForm server={mailServer} editable={editable && can('security.manage')} />
            ) : null}

            <FeishuBotForm bot={feishuBot} editable={editable} />
        </Page>
    );
}

function WatermarkForm({ watermark, editable }: { watermark: Watermark; editable: boolean }) {
    const t = useT();
    const form = useForm({ ...watermark });

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put('/settings/watermark', { preserveScroll: true, onSuccess: () => form.setDefaults() });
    }

    return (
        <form className="mt-6 space-y-6" onSubmit={submit}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('Image watermark')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    <p className="text-sm text-zinc-500 dark:text-zinc-400">
                        {t('Used where a record asks for watermarked images, such as an article.')}
                    </p>
                    <TextField
                        id="watermark_text"
                        label={t('Watermark text')}
                        hint={t('Leave empty to use the site name.')}
                        maxLength={60}
                        disabled={!editable}
                        value={form.data.text}
                        onChange={(e) => form.setData('text', e.target.value)}
                        error={form.errors.text}
                    />
                    <SelectField
                        id="watermark_position"
                        label={t('Position')}
                        disabled={!editable}
                        value={form.data.position}
                        onChange={(value) => form.setData('position', value as Watermark['position'])}
                        error={form.errors.position}
                        options={[
                            { value: 'bottom-right', label: t('Bottom right') },
                            { value: 'tiled', label: t('Tiled') },
                        ]}
                    />
                    <TextField
                        id="watermark_opacity"
                        label={t('Opacity (%)')}
                        type="number"
                        min={10}
                        max={90}
                        disabled={!editable}
                        value={String(form.data.opacity)}
                        onChange={(e) => form.setData('opacity', Number(e.target.value))}
                        error={form.errors.opacity}
                    />
                    <SwitchField
                        id="watermark_viewer"
                        label={t('Stamp private images with the viewer')}
                        description={t("Every view of a private image carries the viewer's name, email and time.")}
                        disabled={!editable}
                        checked={form.data.viewer}
                        onCheckedChange={(checked) => form.setData('viewer', checked)}
                    />
                </CardContent>
            </Card>
            {editable ? (
                <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
            ) : null}
        </form>
    );
}

function FeishuBotForm({ bot, editable }: { bot: FeishuBot; editable: boolean }) {
    const t = useT();
    const form = useForm({ webhook: bot.webhook, secret: '', clear_secret: false });
    const [testing, setTesting] = useState(false);

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put('/settings/feishu-bot', {
            preserveScroll: true,
            onSuccess: () => {
                form.setData('secret', '');
                form.setData('clear_secret', false);
                form.setDefaults();
            },
        });
    }

    function sendTest() {
        setTesting(true);
        router.post('/settings/feishu-bot/test', {}, { preserveScroll: true, onFinish: () => setTesting(false) });
    }

    return (
        <form className="mt-6 space-y-6" autoComplete="off" onSubmit={submit}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('Feishu group')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    <p className="text-sm text-zinc-500 dark:text-zinc-400">
                        {t('Team alerts, such as a plan ending, are also posted to this group by its custom bot.')}
                    </p>
                    <TextField
                        id="feishu_bot_webhook"
                        label={t('Webhook URL')}
                        placeholder="https://open.feishu.cn/open-apis/bot/v2/hook/..."
                        autoComplete="off"
                        disabled={!editable}
                        value={form.data.webhook}
                        onChange={(e) => form.setData('webhook', e.target.value)}
                        error={form.errors.webhook}
                    />
                    <TextField
                        id="feishu_bot_secret"
                        label={t('Signing secret')}
                        type="password"
                        autoComplete="new-password"
                        hint={
                            bot.has_secret
                                ? t('Set. Leave empty to keep it.')
                                : t('Only if the bot has signature verification on.')
                        }
                        disabled={!editable || form.data.clear_secret}
                        value={form.data.secret}
                        onChange={(e) => form.setData('secret', e.target.value)}
                        error={form.errors.secret}
                    />
                    {bot.has_secret ? (
                        <SwitchField
                            id="feishu_bot_clear_secret"
                            label={t('Remove the signing secret')}
                            disabled={!editable}
                            checked={form.data.clear_secret}
                            onCheckedChange={(checked) => form.setData('clear_secret', checked)}
                        />
                    ) : null}
                </CardContent>
            </Card>
            {editable ? (
                <div className="flex gap-2">
                    <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                    {bot.webhook ? (
                        <Button type="button" variant="outline" disabled={testing || form.isDirty} onClick={sendTest}>
                            {testing ? t('Sending...') : t('Send test message')}
                        </Button>
                    ) : null}
                </div>
            ) : null}
        </form>
    );
}

function MailServerForm({ server, editable }: { server: MailServer; editable: boolean }) {
    const t = useT();
    const form = useForm({
        host: server.host,
        port: server.port,
        encryption: server.encryption,
        username: server.username,
        password: '',
        from_address: server.from_address,
        from_name: server.from_name,
    });
    const [testing, setTesting] = useState(false);

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put('/settings/mail-server', {
            preserveScroll: true,
            onSuccess: () => {
                form.setData('password', '');
                form.setDefaults();
            },
        });
    }

    function sendTest() {
        setTesting(true);
        router.post('/settings/mail-server/test', {}, { preserveScroll: true, onFinish: () => setTesting(false) });
    }

    return (
        <form className="mt-6 space-y-6" onSubmit={submit}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('Mail server')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    <p className="text-sm text-zinc-500 dark:text-zinc-400">
                        {t(
                            'Leave the host empty to send through the platform. Password reset and verification emails fall back to the platform if this server fails.',
                        )}
                    </p>
                    {server.last_error ? (
                        <p role="alert" className="text-sm text-red-600">
                            {t('Last delivery failed:')} {server.last_error}
                        </p>
                    ) : null}
                    <TextField
                        id="mail_host"
                        label={t('SMTP host')}
                        placeholder="smtp.example.com"
                        disabled={!editable}
                        value={form.data.host}
                        onChange={(e) => form.setData('host', e.target.value)}
                        error={form.errors.host}
                    />
                    <SelectField
                        id="mail_port"
                        label={t('Port')}
                        disabled={!editable}
                        value={String(form.data.port)}
                        onChange={(value) => form.setData('port', Number(value))}
                        error={form.errors.port}
                        options={['587', '465', '25', '2525'].map((port) => ({ value: port, label: port }))}
                    />
                    <SelectField
                        id="mail_encryption"
                        label={t('Encryption')}
                        disabled={!editable}
                        value={form.data.encryption}
                        onChange={(value) => form.setData('encryption', value as MailServer['encryption'])}
                        error={form.errors.encryption}
                        options={[
                            { value: 'starttls', label: 'STARTTLS' },
                            { value: 'tls', label: 'TLS' },
                        ]}
                    />
                    <TextField
                        id="mail_username"
                        label={t('Username')}
                        autoComplete="off"
                        disabled={!editable}
                        value={form.data.username}
                        onChange={(e) => form.setData('username', e.target.value)}
                        error={form.errors.username}
                    />
                    <TextField
                        id="mail_password"
                        label={t('Password')}
                        type="password"
                        autoComplete="new-password"
                        hint={server.has_password ? t('Set. Leave empty to keep it.') : undefined}
                        disabled={!editable}
                        value={form.data.password}
                        onChange={(e) => form.setData('password', e.target.value)}
                        error={form.errors.password}
                    />
                    <TextField
                        id="mail_from_address"
                        label={t('From address')}
                        type="email"
                        hint={t(
                            'An address the server is allowed to send from, with SPF and DKIM set up for its domain.',
                        )}
                        disabled={!editable}
                        value={form.data.from_address}
                        onChange={(e) => form.setData('from_address', e.target.value)}
                        error={form.errors.from_address}
                    />
                    <TextField
                        id="mail_from_name"
                        label={t('From name')}
                        hint={t('Leave empty to use the site name.')}
                        disabled={!editable}
                        value={form.data.from_name}
                        onChange={(e) => form.setData('from_name', e.target.value)}
                        error={form.errors.from_name}
                    />
                </CardContent>
            </Card>
            {editable ? (
                <div className="flex gap-2">
                    <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                    {server.host ? (
                        <Button type="button" variant="outline" disabled={testing || form.isDirty} onClick={sendTest}>
                            {testing ? t('Sending...') : t('Send test email')}
                        </Button>
                    ) : null}
                </div>
            ) : null}
        </form>
    );
}
