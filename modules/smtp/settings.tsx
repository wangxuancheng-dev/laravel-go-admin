import { router, useForm } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { PasswordField, SelectField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';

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

export default function MailServerForm({ server }: { server: MailServer }) {
    const t = useT();
    const can = useCan();
    const editable = can('settings.manage') && can('security.manage');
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
                    <PasswordField
                        id="mail_password"
                        label={t('Password')}
                        autoComplete="new-password"
                        saved={server.has_password}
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
