import { router, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { SelectField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Page } from '@/components/page';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

type Policy = {
    min_password_length: number;
    lockout_attempts: number;
    lockout_minutes: number;
    session_max_days: number;
    operation_days: number;
    security_days: number;
    oplog_redact_keys?: string;
};

type FeishuLogin = {
    region: 'feishu' | 'lark';
    app_id: string;
    has_secret: boolean;
    tenant_keys: string[];
};

type Entry = { id: number; cidr: string; note?: string | null };

export default function LoginSecurity({
    policy,
    entries,
    oplog_default_redact_keys: defaultRedactKeys = '',
    allowlist_enabled: allowlistEnabled,
    max_log_days: maxLogDays,
    feishu_login: feishuLogin,
    feishu_login_enabled: feishuLoginEnabled,
    feishu_login_callbacks: feishuLoginCallbacks,
}: {
    policy: Policy;
    entries: Entry[];
    oplog_default_redact_keys?: string;
    allowlist_enabled: boolean;
    max_log_days: number;
    feishu_login?: FeishuLogin;
    feishu_login_enabled: boolean;
    feishu_login_callbacks?: Record<FeishuLogin['region'], string>;
}) {
    const t = useT();
    const retentionHint = maxLogDays < 3650 ? t('Up to {days} days on your plan', { days: maxLogDays }) : undefined;
    const base = useBase();
    const form = useForm({
        min_password_length: policy.min_password_length,
        lockout_attempts: policy.lockout_attempts,
        lockout_minutes: policy.lockout_minutes,
        session_max_days: policy.session_max_days,
        operation_days: policy.operation_days,
        security_days: policy.security_days,
        oplog_redact_keys: policy.oplog_redact_keys ?? '',
    });
    useUnsavedChanges(form.isDirty && !form.processing);
    const allow = useForm({ cidr: '', note: '' });
    const confirm = useConfirm();
    const { busy, confirmThen } = useVisitLock();

    function savePolicy(event: FormEvent) {
        event.preventDefault();
        if (form.processing) return;
        form.put(`${base}/login-security`, { onSuccess: () => form.setDefaults() });
    }

    async function addAllow(event: FormEvent) {
        event.preventDefault();
        if (allow.processing) return;
        if (
            entries.length === 0 &&
            !(await confirm({
                title: t('Turn on the sign-in allowlist?'),
                description: t(
                    'Once the first entry is added, sign-ins from any address outside the list are blocked. Make sure your own IP is covered.',
                ),
                confirmLabel: t('Add'),
                destructive: true,
            }))
        ) {
            return;
        }
        allow.post(`${base}/login-security/allowlist`, {
            onSuccess: () => allow.reset(),
        });
    }

    async function removeAllow(entry: Entry) {
        await confirmThen(
            () =>
                confirm({
                    title: t('Delete allowlist entry {cidr}?', { cidr: entry.cidr }),
                    description:
                        entries.length === 1
                            ? t('This is the last entry; sign-ins will be allowed from any address.')
                            : t('Sign-ins from this address are blocked unless another entry covers it.'),
                    confirmLabel: t('Delete'),
                    destructive: true,
                }),
            (opts) => router.delete(`${base}/login-security/allowlist/${entry.id}`, opts),
        );
    }

    return (
        <Page title={t('Login security')}>
            <div className="space-y-6">
                <Card>
                    <CardHeader>
                        <CardTitle>{t('Password & lockout')}</CardTitle>
                        <CardDescription>
                            {t('Minimum length applies to new passwords; lockout limits failed sign-ins per email+IP.')}
                        </CardDescription>
                    </CardHeader>
                    <CardContent>
                        <form className="grid max-w-xl gap-3 sm:grid-cols-3" onSubmit={savePolicy}>
                            <TextField
                                id="min_password_length"
                                label={t('Min password length')}
                                type="number"
                                value={String(form.data.min_password_length)}
                                onChange={(e) => form.setData('min_password_length', Number(e.target.value) || 8)}
                                error={form.errors.min_password_length}
                            />
                            <TextField
                                id="lockout_attempts"
                                label={t('Lockout attempts')}
                                type="number"
                                value={String(form.data.lockout_attempts)}
                                onChange={(e) => form.setData('lockout_attempts', Number(e.target.value) || 5)}
                                error={form.errors.lockout_attempts}
                            />
                            <TextField
                                id="lockout_minutes"
                                label={t('Lockout window (min)')}
                                type="number"
                                value={String(form.data.lockout_minutes)}
                                onChange={(e) => form.setData('lockout_minutes', Number(e.target.value) || 1)}
                                error={form.errors.lockout_minutes}
                            />
                            <TextField
                                id="session_max_days"
                                label={t('Sign-in lasts (days)')}
                                type="number"
                                value={String(form.data.session_max_days)}
                                onChange={(e) => form.setData('session_max_days', Number(e.target.value) || 7)}
                                error={form.errors.session_max_days}
                                hint={t('Sign in again after this, even when active')}
                            />
                            <TextField
                                id="operation_days"
                                label={t('Operation log retention (days)')}
                                type="number"
                                value={String(form.data.operation_days)}
                                onChange={(e) => form.setData('operation_days', Number(e.target.value) || 90)}
                                error={form.errors.operation_days}
                                hint={retentionHint}
                            />
                            <TextField
                                id="security_days"
                                label={t('Security log retention (days)')}
                                type="number"
                                value={String(form.data.security_days)}
                                onChange={(e) => form.setData('security_days', Number(e.target.value) || 365)}
                                error={form.errors.security_days}
                                hint={retentionHint}
                            />
                            <div className="sm:col-span-3">
                                <TextField
                                    id="oplog_redact_keys"
                                    label={t('Extra operation-log redact fields')}
                                    value={form.data.oplog_redact_keys}
                                    onChange={(e) => form.setData('oplog_redact_keys', e.target.value)}
                                    error={form.errors.oplog_redact_keys}
                                    hint={t('Comma-separated field names, in addition to: {keys}', {
                                        keys: defaultRedactKeys,
                                    })}
                                />
                            </div>
                            <div className="sm:col-span-3">
                                <Button disabled={form.processing}>{t('Save policy')}</Button>
                            </div>
                        </form>
                    </CardContent>
                </Card>

                {allowlistEnabled || entries.length > 0 ? (
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('IP allowlist')}</CardTitle>
                            <CardDescription>
                                {allowlistEnabled
                                    ? t(
                                          'Empty list allows every IP. When any entry exists, only matching IPs or CIDRs can open the console.',
                                      )
                                    : t(
                                          "Your plan doesn't include the IP allowlist, so these entries aren't enforced.",
                                      )}
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="space-y-4">
                            <div className="overflow-x-auto">
                                <table className="w-full min-w-[28rem] text-sm">
                                    <thead>
                                        <tr className="text-left text-zinc-500 dark:text-zinc-400">
                                            <th className="py-1">{t('CIDR / IP')}</th>
                                            <th className="py-1">{t('Note')}</th>
                                            <th className="py-1">{t('Actions')}</th>
                                        </tr>
                                    </thead>
                                    <tbody>
                                        {entries.length === 0 ? (
                                            <tr>
                                                <td className="py-3 text-zinc-500 dark:text-zinc-400" colSpan={3}>
                                                    {t('No allowlist entries (open access).')}
                                                </td>
                                            </tr>
                                        ) : (
                                            entries.map((entry) => (
                                                <tr
                                                    key={entry.id}
                                                    className="border-t border-zinc-100 dark:border-zinc-800"
                                                >
                                                    <td className="py-2 font-mono text-xs">{entry.cidr}</td>
                                                    <td className="py-2">{entry.note || '-'}</td>
                                                    <td className="py-2">
                                                        <Button
                                                            variant="destructive"
                                                            size="sm"
                                                            disabled={busy}
                                                            onClick={() => removeAllow(entry)}
                                                        >
                                                            {t('Delete')}
                                                        </Button>
                                                    </td>
                                                </tr>
                                            ))
                                        )}
                                    </tbody>
                                </table>
                            </div>
                            {allowlistEnabled ? (
                                <form className="grid max-w-xl gap-3 sm:grid-cols-3" onSubmit={addAllow}>
                                    <TextField
                                        id="cidr"
                                        label={t('CIDR / IP')}
                                        required
                                        value={allow.data.cidr}
                                        onChange={(e) => allow.setData('cidr', e.target.value)}
                                        error={allow.errors.cidr}
                                        hint={t('203.0.113.10 or 10.0.0.0/8')}
                                    />
                                    <TextField
                                        id="note"
                                        label={t('Note')}
                                        value={allow.data.note}
                                        onChange={(e) => allow.setData('note', e.target.value)}
                                    />
                                    <div className="flex items-end">
                                        <Button disabled={allow.processing}>{t('Add')}</Button>
                                    </div>
                                </form>
                            ) : null}
                        </CardContent>
                    </Card>
                ) : null}
            </div>

            {feishuLoginEnabled && feishuLogin && feishuLoginCallbacks ? (
                <FeishuLoginForm login={feishuLogin} callbacks={feishuLoginCallbacks} />
            ) : null}
        </Page>
    );
}

function FeishuLoginForm({
    login,
    callbacks,
}: {
    login: FeishuLogin;
    callbacks: Record<FeishuLogin['region'], string>;
}) {
    const base = useBase();
    const t = useT();
    const form = useForm({
        region: login.region,
        app_id: login.app_id,
        app_secret: '',
        tenant_keys: login.tenant_keys.join(', '),
    });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put(`${base}/login-security/feishu`, {
            preserveScroll: true,
            onSuccess: () => {
                form.setData('app_secret', '');
                form.setDefaults();
            },
        });
    }

    return (
        <form className="mt-6 space-y-6" onSubmit={submit}>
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
                        hint={t('Leave empty to turn Feishu login off.')}
                        value={form.data.app_id}
                        onChange={(e) => form.setData('app_id', e.target.value)}
                        error={form.errors.app_id}
                    />
                    <TextField
                        id="feishu_login_app_secret"
                        label={t('App secret')}
                        type="password"
                        autoComplete="off"
                        hint={login.has_secret ? t('Set. Leave empty to keep it.') : undefined}
                        value={form.data.app_secret}
                        onChange={(e) => form.setData('app_secret', e.target.value)}
                        error={form.errors.app_secret}
                    />
                    <TextField
                        id="feishu_login_tenant_keys"
                        label={t('Trusted organizations')}
                        placeholder="tenant_key, ..."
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
                        readOnly
                        value={callbacks[form.data.region]}
                    />
                </CardContent>
            </Card>
            <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
        </form>
    );
}
