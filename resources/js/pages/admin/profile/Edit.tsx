import { Link, useForm } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { FileField, TextField } from '@/components/form-fields';
import { ModuleSections, type Section } from '@/components/module-sections';
import { Page } from '@/components/page';
import { SessionList, useDeviceName, type DeviceSession } from '@/components/session-list';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { registerPasskey } from '@/lib/passkeys';
import { toast } from '@/lib/toast';
import { useBase } from '@/lib/utils';

type ProfileUser = {
    id: number;
    name: string;
    email: string;
    avatar?: string | null;
};

type Passkey = { id: number; name: string; created_at: string };

export default function ProfileEdit({
    user,
    avatar_url,
    two_factor_enabled,
    two_factor_required,
    passkeys = [],
    sessions: devices = [],
    sections = [],
}: {
    user: ProfileUser;
    avatar_url?: string | null;
    two_factor_enabled?: boolean;
    two_factor_required?: boolean;
    passkeys?: Passkey[];
    sessions?: DeviceSession[];
    sections?: Section[];
}) {
    const t = useT();
    const base = useBase();
    const [avatarFile, setAvatarFile] = useState<File | null>(null);
    const [passkeyBusy, setPasskeyBusy] = useState(false);
    const [passkeyPassword, setPasskeyPassword] = useState('');
    const [passkeyCode, setPasskeyCode] = useState('');
    const form = useForm({
        name: user.name,
        email: user.email,
        password: '',
        password_confirmation: '',
        current_password: '',
        avatar: null as File | null,
    });
    const sessions = useForm({});
    const disable2fa = useForm({ code: '' });
    const removePasskey = useForm({});
    const confirm = useConfirm();
    const deviceName = useDeviceName();
    useUnsavedChanges((form.isDirty || avatarFile !== null) && !form.processing);

    async function disableTwoFactor(event: FormEvent) {
        event.preventDefault();
        const ok = await confirm({
            title: t('Disable two-factor authentication?'),
            description: t('Signing in will only need your password until you enable it again.'),
            confirmLabel: t('Disable two-factor'),
            destructive: true,
        });
        if (ok) disable2fa.delete(`${base}/profile/two-factor`);
    }

    async function deletePasskey(key: Passkey) {
        const ok = await confirm({
            title: t('Remove passkey "{name}"?', { name: key.name }),
            description: t('You can no longer sign in with this device passkey.'),
            confirmLabel: t('Remove'),
            destructive: true,
        });
        if (ok)
            removePasskey.delete(`${base}/profile/passkeys/${key.id}`, {
                preserveScroll: true,
            });
    }

    async function signOutOthers() {
        const ok = await confirm({
            title: t('Sign out other sessions?'),
            description: t('Every other browser and device signed in to your account is signed out.'),
            confirmLabel: t('Sign out other sessions'),
            destructive: true,
        });
        if (ok)
            sessions.post(`${base}/profile/sessions/logout-others`, {
                preserveScroll: true,
            });
    }

    async function signOutDevice(device: DeviceSession) {
        const ok = await confirm({
            title: t('Sign out of {device}?', { device: deviceName(device) }),
            description: t('That browser is signed out on its next request.'),
            confirmLabel: t('Sign out'),
            destructive: true,
        });
        if (ok) sessions.delete(`${base}/profile/sessions/${device.id}`, { preserveScroll: true });
    }

    async function addPasskey() {
        setPasskeyBusy(true);
        try {
            await registerPasskey(base, passkeyPassword, passkeyCode);
            setPasskeyPassword('');
            setPasskeyCode('');
            window.location.reload();
        } catch (error) {
            console.error(error);
            toast.error(t('Could not register passkey.'));
        } finally {
            setPasskeyBusy(false);
        }
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            avatar: avatarFile,
        }));
        form.post(`${base}/profile`, {
            forceFormData: true,
            onSuccess: () => setAvatarFile(null),
            onFinish: () => form.reset('current_password'),
        });
    }

    return (
        <Page title={t('Profile')}>
            <div className="space-y-6">
                <Card>
                    <CardHeader>
                        <CardTitle>{t('Account')}</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <form className="max-w-xl space-y-4" autoComplete="off" onSubmit={submit}>
                            <TextField
                                id="name"
                                label={t('Name')}
                                autoComplete="off"
                                required
                                value={form.data.name}
                                onChange={(e) => form.setData('name', e.target.value)}
                                error={form.errors.name}
                            />
                            <TextField
                                id="email"
                                label={t('Email')}
                                type="email"
                                autoComplete="off"
                                required
                                value={form.data.email}
                                onChange={(e) => form.setData('email', e.target.value)}
                                error={form.errors.email}
                            />
                            <TextField
                                id="password"
                                label={t('New password')}
                                type="password"
                                autoComplete="new-password"
                                value={form.data.password}
                                onChange={(e) => form.setData('password', e.target.value)}
                                error={form.errors.password}
                                hint={t('Leave blank to keep your current password.')}
                            />
                            <TextField
                                id="password_confirmation"
                                label={t('Confirm password')}
                                type="password"
                                autoComplete="new-password"
                                value={form.data.password_confirmation}
                                onChange={(e) => form.setData('password_confirmation', e.target.value)}
                                error={form.errors.password_confirmation}
                            />
                            <TextField
                                id="current_password"
                                label={t('Current password')}
                                type="password"
                                autoComplete="new-password"
                                value={form.data.current_password}
                                onChange={(e) => form.setData('current_password', e.target.value)}
                                error={form.errors.current_password}
                                hint={t('Required to change your email or password.')}
                            />
                            <FileField
                                id="avatar"
                                label={t('Avatar')}
                                accept="image/*"
                                disabled={form.processing}
                                buttonLabel={t('Choose image')}
                                fileName={avatarFile?.name}
                                onChange={(files) => setAvatarFile(files?.[0] ?? null)}
                                error={form.errors.avatar}
                            >
                                {avatar_url ? (
                                    <img
                                        src={avatar_url}
                                        alt=""
                                        className="h-16 w-16 rounded-full object-cover ring-1 ring-zinc-200"
                                    />
                                ) : null}
                            </FileField>
                            <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                        </form>
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle>{t('Two-factor authentication')}</CardTitle>
                    </CardHeader>
                    <CardContent className="space-y-3">
                        {!two_factor_enabled ? (
                            <Button asChild>
                                <Link href={`${base}/profile/two-factor`}>{t('Enable two-factor')}</Link>
                            </Button>
                        ) : two_factor_required ? (
                            <p className="text-sm text-zinc-600 dark:text-zinc-400">
                                {t('Enabled. Every account must keep two-factor authentication on.')}
                            </p>
                        ) : (
                            <form className="flex max-w-sm flex-col gap-2" onSubmit={disableTwoFactor}>
                                <TextField
                                    id="disable_code"
                                    label={t('Authentication code')}
                                    value={disable2fa.data.code}
                                    onChange={(e) => disable2fa.setData('code', e.target.value)}
                                    error={disable2fa.errors.code}
                                />
                                <Button variant="outline" disabled={disable2fa.processing}>
                                    {t('Disable two-factor')}
                                </Button>
                            </form>
                        )}
                        <Button asChild variant="ghost" size="sm">
                            <Link href={`${base}/notifications/preferences`}>{t('Notification preferences')}</Link>
                        </Button>
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle>{t('Passkeys')}</CardTitle>
                    </CardHeader>
                    <CardContent className="space-y-3">
                        <ul className="space-y-2 text-sm">
                            {passkeys.length === 0 ? (
                                <li className="text-zinc-500 dark:text-zinc-400">{t('No passkeys yet.')}</li>
                            ) : (
                                passkeys.map((key) => (
                                    <li
                                        key={key.id}
                                        className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between"
                                    >
                                        <span className="min-w-0 break-words">{key.name}</span>
                                        <Button
                                            variant="outline"
                                            size="sm"
                                            className="w-fit shrink-0"
                                            disabled={removePasskey.processing}
                                            onClick={() => deletePasskey(key)}
                                        >
                                            {t('Remove')}
                                        </Button>
                                    </li>
                                ))
                            )}
                        </ul>
                        <div className="max-w-sm space-y-3">
                            <TextField
                                id="passkey_current_password"
                                label={t('Current password')}
                                type="password"
                                required
                                autoComplete="current-password"
                                value={passkeyPassword}
                                onChange={(event) => setPasskeyPassword(event.target.value)}
                            />
                            {two_factor_enabled ? (
                                <TextField
                                    id="passkey_code"
                                    label={t('Authentication code')}
                                    required
                                    inputMode="numeric"
                                    autoComplete="one-time-code"
                                    value={passkeyCode}
                                    onChange={(event) => setPasskeyCode(event.target.value)}
                                />
                            ) : null}
                        </div>
                        <Button
                            type="button"
                            variant="outline"
                            disabled={
                                passkeyBusy || passkeyPassword === '' || (two_factor_enabled && passkeyCode === '')
                            }
                            onClick={addPasskey}
                        >
                            {passkeyBusy ? t('Waiting...') : t('Add passkey')}
                        </Button>
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle>{t('Signed-in browsers')}</CardTitle>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        <SessionList sessions={devices} busy={sessions.processing} onSignOut={signOutDevice} />
                        <Button variant="outline" disabled={sessions.processing} onClick={signOutOthers}>
                            {t('Sign out other sessions')}
                        </Button>
                    </CardContent>
                </Card>

                <ModuleSections page="profile" sections={sections} />
            </div>
        </Page>
    );
}
