import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { PasswordField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';

import { SitePanel } from './OrderParts';
import { PhoneCodeForm } from './PhoneCodeForm';

export type AccountMember = {
    id: number;
    name: string;
    email: string;
    phone: string;
    email_verified: boolean;
    phone_verified: boolean;
    has_password: boolean;
    provider: string | null;
    created_at: string;
};

// Password fields here ask for new-password, the current one too: with any other value browsers
// fill in a saved sign-in, and its email lands in the field above.
function PanelForm({
    onSubmit,
    children,
    busy,
}: {
    onSubmit: (e: FormEvent) => void;
    children: React.ReactNode;
    busy: boolean;
}) {
    const t = useT();
    return (
        <form onSubmit={onSubmit} autoComplete="off">
            <div className="grid gap-4 p-5">{children}</div>
            <footer className="flex justify-end border-t border-zinc-100 bg-zinc-50/60 px-5 py-3 dark:border-white/5 dark:bg-white/[0.02]">
                <Button type="submit" size="sm" disabled={busy}>
                    {t('Save')}
                </Button>
            </footer>
        </form>
    );
}

export function ProfileForm({ member }: { member: AccountMember }) {
    const t = useT();
    const form = useForm({ name: member.name });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put('/members/account', { preserveScroll: true });
    }

    return (
        <SitePanel title={t('Profile')}>
            <PanelForm onSubmit={submit} busy={form.processing}>
                <TextField
                    id="name"
                    label={t('Name')}
                    required
                    autoComplete="name"
                    value={form.data.name}
                    onChange={(e) => form.setData('name', e.target.value)}
                    error={form.errors.name}
                />
            </PanelForm>
        </SitePanel>
    );
}

export function EmailForm({ member }: { member: AccountMember }) {
    const t = useT();
    const form = useForm({ email: '', current_password: '' });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put('/members/account/email', { preserveScroll: true, onSuccess: () => form.reset() });
    }

    return (
        <SitePanel title={member.email ? t('Change email') : t('Add email')}>
            <PanelForm onSubmit={submit} busy={form.processing}>
                <TextField
                    id="new_email"
                    label={t('New email')}
                    type="email"
                    autoComplete="off"
                    required
                    value={form.data.email}
                    onChange={(e) => form.setData('email', e.target.value)}
                    hint={t('We will email a link to the new address; the change takes effect once you open it.')}
                    error={form.errors.email}
                />
                {member.has_password ? (
                    <PasswordField
                        id="email_current_password"
                        label={t('Current password')}
                        autoComplete="new-password"
                        required
                        value={form.data.current_password}
                        onChange={(e) => form.setData('current_password', e.target.value)}
                        error={form.errors.current_password}
                    />
                ) : null}
            </PanelForm>
        </SitePanel>
    );
}

export function PasswordForm({ member }: { member: AccountMember }) {
    const t = useT();
    const form = useForm({ name: member.name, current_password: '', password: '', password_confirmation: '' });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put('/members/account', {
            preserveScroll: true,
            onSuccess: () => form.reset('current_password', 'password', 'password_confirmation'),
        });
    }

    return (
        <SitePanel title={member.has_password ? t('Change password') : t('Set a password')}>
            <PanelForm onSubmit={submit} busy={form.processing}>
                {member.has_password ? (
                    <PasswordField
                        id="current_password"
                        label={t('Current password')}
                        autoComplete="new-password"
                        required
                        value={form.data.current_password}
                        onChange={(e) => form.setData('current_password', e.target.value)}
                        error={form.errors.current_password}
                    />
                ) : null}
                <div className="grid gap-4 sm:grid-cols-2">
                    <PasswordField
                        id="password"
                        label={t('New password')}
                        autoComplete="new-password"
                        required
                        value={form.data.password}
                        onChange={(e) => form.setData('password', e.target.value)}
                        error={form.errors.password}
                    />
                    <PasswordField
                        id="password_confirmation"
                        label={t('Confirm password')}
                        autoComplete="new-password"
                        required
                        value={form.data.password_confirmation}
                        onChange={(e) => form.setData('password_confirmation', e.target.value)}
                        error={form.errors.password_confirmation}
                    />
                </div>
            </PanelForm>
        </SitePanel>
    );
}

export function PhoneForm({ member }: { member: AccountMember }) {
    const t = useT();
    return (
        <SitePanel title={member.phone_verified ? t('Change phone number') : t('Add phone number')}>
            <div className="p-5">
                <PhoneCodeForm
                    codeUrl="/members/account/phone/code"
                    submitUrl="/members/account/phone"
                    method="put"
                    submitLabel={t('Save')}
                    busyLabel={t('Saving...')}
                />
            </div>
        </SitePanel>
    );
}
