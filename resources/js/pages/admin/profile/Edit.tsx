import { useForm } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';

type ProfileUser = {
    id: number;
    name: string;
    email: string;
    avatar?: string | null;
};

export default function ProfileEdit({ user, avatar_url }: { user: ProfileUser; avatar_url?: string | null }) {
    const t = useT();
    const base = useBase();
    const [avatarFile, setAvatarFile] = useState<File | null>(null);
    const form = useForm({
        name: user.name,
        email: user.email,
        password: '',
        password_confirmation: '',
        avatar: null as File | null,
    });
    const sessions = useForm({});

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            avatar: avatarFile,
        }));
        form.post(`${base}/profile`, { forceFormData: true });
    }

    return (
        <Page title={t('Profile')}>
            <div className="space-y-6">
                <Card>
                    <CardHeader>
                        <CardTitle>{t('Account')}</CardTitle>
                        <CardDescription>{t('Update your name, email, password, and avatar.')}</CardDescription>
                    </CardHeader>
                    <CardContent>
                        <form className="max-w-xl space-y-4" onSubmit={submit}>
                            <TextField
                                id="name"
                                label={t('Name')}
                                required
                                value={form.data.name}
                                onChange={(e) => form.setData('name', e.target.value)}
                                error={form.errors.name}
                            />
                            <TextField
                                id="email"
                                label={t('Email')}
                                type="email"
                                required
                                value={form.data.email}
                                onChange={(e) => form.setData('email', e.target.value)}
                                error={form.errors.email}
                            />
                            <TextField
                                id="password"
                                label={t('New password')}
                                type="password"
                                value={form.data.password}
                                onChange={(e) => form.setData('password', e.target.value)}
                                error={form.errors.password}
                                hint={t('Leave blank to keep your current password.')}
                            />
                            <TextField
                                id="password_confirmation"
                                label={t('Confirm password')}
                                type="password"
                                value={form.data.password_confirmation}
                                onChange={(e) => form.setData('password_confirmation', e.target.value)}
                                error={form.errors.password_confirmation}
                            />
                            <div className="space-y-2">
                                <label htmlFor="avatar" className="text-sm font-medium">
                                    {t('Avatar')}
                                </label>
                                {avatar_url ? (
                                    <img
                                        src={avatar_url}
                                        alt=""
                                        className="h-16 w-16 rounded-full object-cover ring-1 ring-zinc-200"
                                    />
                                ) : null}
                                <input
                                    id="avatar"
                                    type="file"
                                    accept="image/*"
                                    onChange={(e) => setAvatarFile(e.target.files?.[0] ?? null)}
                                />
                                {form.errors.avatar ? (
                                    <p role="alert" className="text-sm text-red-600">
                                        {t(form.errors.avatar)}
                                    </p>
                                ) : null}
                            </div>
                            <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                        </form>
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle>{t('Sessions')}</CardTitle>
                        <CardDescription>
                            {t('Sign out of other browsers and devices. Your current session stays signed in.')}
                        </CardDescription>
                    </CardHeader>
                    <CardContent>
                        <Button
                            variant="outline"
                            disabled={sessions.processing}
                            onClick={() => sessions.post(`${base}/profile/sessions/logout-others`)}
                        >
                            {t('Sign out other sessions')}
                        </Button>
                    </CardContent>
                </Card>
            </div>
        </Page>
    );
}
