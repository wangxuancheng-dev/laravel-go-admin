import { router, useForm } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { PasswordField, SelectField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Label } from '@/components/ui/label';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';

type MailServer = {
    host: string;
    port: number;
    encryption: Encryption;
    username: string;
    has_password: boolean;
    from_address: string;
    from_name: string;
    enabled: boolean;
    last_error: string;
};

type Encryption = 'tls' | 'starttls' | 'none';

type ServerDraft = {
    host: string;
    port: number;
    encryption: Encryption;
    username: string;
    password: string;
    from_address: string;
    from_name: string;
    enabled: boolean;
    has_password: boolean;
    last_error: string;
};

function blankServer(): ServerDraft {
    return {
        host: '',
        port: 587,
        encryption: 'starttls',
        username: '',
        password: '',
        from_address: '',
        from_name: '',
        enabled: true,
        has_password: false,
        last_error: '',
    };
}

function toDraft(server: MailServer): ServerDraft {
    return {
        host: server.host,
        port: server.port || 587,
        encryption: server.encryption || 'starttls',
        username: server.username,
        password: '',
        from_address: server.from_address,
        from_name: server.from_name,
        enabled: server.enabled,
        has_password: server.has_password,
        last_error: server.last_error,
    };
}

const maxServers = 10;

export default function MailServerForm({
    servers,
    plaintext_allowed,
}: {
    servers: MailServer[];
    plaintext_allowed?: boolean;
}) {
    const t = useT();
    const can = useCan();
    const base = useBase();
    const editable = can('settings.manage') && can('security.manage');
    const initial = (servers.length > 0 ? servers.map(toDraft) : [blankServer()]).slice(0, maxServers);
    const form = useForm<{ servers: ServerDraft[] }>({ servers: initial });
    useUnsavedChanges(form.isDirty && !form.processing);
    const [testing, setTesting] = useState<number | null>(null);

    form.transform((data) => ({
        servers: data.servers
            .filter((server) => server.host.trim() !== '')
            .map(({ has_password: _hp, last_error: _le, ...server }) => server),
    }));

    function setServer(index: number, patch: Partial<ServerDraft>) {
        form.setData(
            'servers',
            form.data.servers.map((server, i) => (i === index ? { ...server, ...patch } : server)),
        );
    }

    function addServer() {
        if (form.data.servers.length >= maxServers) return;
        form.setData('servers', [...form.data.servers, blankServer()]);
    }

    function removeServer(index: number) {
        const next = form.data.servers.filter((_, i) => i !== index);
        form.setData('servers', next.length ? next : [blankServer()]);
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put(`${base}/settings/mail-server`, {
            preserveScroll: true,
            onSuccess: () => {
                form.setData(
                    'servers',
                    form.data.servers.map((server) => ({
                        ...server,
                        has_password: server.has_password || server.password.trim() !== '',
                        password: '',
                    })),
                );
                form.setDefaults();
            },
        });
    }

    function sendTest(index: number) {
        setTesting(index);
        router.post(
            `${base}/settings/mail-server/test`,
            { index },
            { preserveScroll: true, onFinish: () => setTesting(null) },
        );
    }

    return (
        <form className="mt-6 space-y-6" onSubmit={submit}>
            <div className="space-y-4">
                <div className="flex items-center justify-between gap-4">
                    <h2 className="text-base font-semibold">{t('Mail servers')}</h2>
                    {editable && form.data.servers.length < maxServers ? (
                        <Button type="button" variant="outline" onClick={addServer}>
                            {t('Add mail server')}
                        </Button>
                    ) : null}
                </div>
                <p className="text-sm text-zinc-500 dark:text-zinc-400">
                    {base.startsWith('/platform')
                        ? t(
                              'Leave every host empty to use the install mailer from the environment. Enabled servers are tried in turn.',
                          )
                        : t(
                              'Leave every host empty to send through the platform. Enabled servers are tried in turn; password reset and verification fall back to the platform if they all fail.',
                          )}
                </p>
                {form.data.servers.map((server, index) => (
                    <Card key={index}>
                        <CardHeader className="flex flex-row items-center justify-between gap-4 space-y-0">
                            <CardTitle>
                                {t('Mail server')} {index + 1}
                            </CardTitle>
                            {editable && form.data.servers.length > 1 ? (
                                <Button type="button" variant="ghost" onClick={() => removeServer(index)}>
                                    {t('Remove')}
                                </Button>
                            ) : null}
                        </CardHeader>
                        <CardContent className="max-w-xl space-y-4">
                            {server.last_error ? (
                                <p role="alert" className="text-sm text-red-600 dark:text-red-400">
                                    {t('Last delivery failed:')} {server.last_error}
                                </p>
                            ) : null}
                            <div className="flex items-center gap-2">
                                <input
                                    id={`mail_enabled_${index}`}
                                    type="checkbox"
                                    className="size-4 rounded border-zinc-300"
                                    disabled={!editable}
                                    checked={server.enabled}
                                    onChange={(e) => setServer(index, { enabled: e.target.checked })}
                                />
                                <Label htmlFor={`mail_enabled_${index}`}>{t('Enabled')}</Label>
                            </div>
                            <TextField
                                id={`mail_host_${index}`}
                                label={t('SMTP host')}
                                placeholder="smtp.example.com"
                                disabled={!editable}
                                value={server.host}
                                onChange={(e) => setServer(index, { host: e.target.value })}
                                error={form.errors[`servers.${index}.host`]}
                            />
                            <SelectField
                                id={`mail_port_${index}`}
                                label={t('Port')}
                                disabled={!editable}
                                value={String(server.port)}
                                onChange={(value) => setServer(index, { port: Number(value) })}
                                error={form.errors[`servers.${index}.port`]}
                                options={['587', '465', '25', '2525', ...(plaintext_allowed ? ['1025'] : [])].map(
                                    (port) => ({ value: port, label: port }),
                                )}
                            />
                            <SelectField
                                id={`mail_encryption_${index}`}
                                label={t('Encryption')}
                                disabled={!editable}
                                value={server.encryption}
                                onChange={(value) =>
                                    setServer(index, { encryption: value as MailServer['encryption'] })
                                }
                                error={form.errors[`servers.${index}.encryption`]}
                                options={[
                                    { value: 'starttls', label: 'STARTTLS' },
                                    { value: 'tls', label: 'TLS' },
                                    ...(plaintext_allowed ? [{ value: 'none', label: t('None (local only)') }] : []),
                                ]}
                            />
                            <TextField
                                id={`mail_username_${index}`}
                                label={t('Username')}
                                autoComplete="off"
                                disabled={!editable}
                                value={server.username}
                                onChange={(e) => setServer(index, { username: e.target.value })}
                                error={form.errors[`servers.${index}.username`]}
                            />
                            <PasswordField
                                id={`mail_password_${index}`}
                                label={t('Password')}
                                autoComplete="new-password"
                                saved={server.has_password}
                                hint={server.has_password ? t('Set. Leave empty to keep it.') : undefined}
                                disabled={!editable}
                                value={server.password}
                                onChange={(e) => setServer(index, { password: e.target.value })}
                                error={form.errors[`servers.${index}.password`]}
                            />
                            <TextField
                                id={`mail_from_address_${index}`}
                                label={t('From address')}
                                type="email"
                                hint={t(
                                    'An address the server is allowed to send from, with SPF and DKIM set up for its domain.',
                                )}
                                disabled={!editable}
                                value={server.from_address}
                                onChange={(e) => setServer(index, { from_address: e.target.value })}
                                error={form.errors[`servers.${index}.from_address`]}
                            />
                            <TextField
                                id={`mail_from_name_${index}`}
                                label={t('From name')}
                                hint={t('Leave empty to use the site name.')}
                                disabled={!editable}
                                value={server.from_name}
                                onChange={(e) => setServer(index, { from_name: e.target.value })}
                                error={form.errors[`servers.${index}.from_name`]}
                            />
                            {editable && server.host && !form.isDirty ? (
                                <Button
                                    type="button"
                                    variant="outline"
                                    disabled={testing !== null}
                                    onClick={() => sendTest(index)}
                                >
                                    {testing === index ? t('Sending...') : t('Send test email')}
                                </Button>
                            ) : null}
                        </CardContent>
                    </Card>
                ))}
            </div>
            {editable ? (
                <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
            ) : null}
        </form>
    );
}
