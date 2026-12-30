import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';

type Stores = {
    ios_url: string;
    ios_build: number;
    google_url: string;
    google_build: number;
    china_url: string;
    china_build: number;
};

export default function AppStoresForm({ stores }: { stores: Stores }) {
    const t = useT();
    const base = useBase();
    const editable = useCan()('settings.manage');
    const form = useForm(stores);
    useUnsavedChanges(form.isDirty && !form.processing);

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put(`${base}/settings/member-app`, { preserveScroll: true, onSuccess: () => form.setDefaults() });
    }

    const rows = [
        { url: 'ios_url', build: 'ios_build', label: 'App Store' },
        { url: 'google_url', build: 'google_build', label: 'Google Play' },
        { url: 'china_url', build: 'china_build', label: t('Android in mainland China') },
    ] as const;

    return (
        <form className="mt-6 space-y-6" onSubmit={submit}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('Member app')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    <p className="text-sm text-zinc-500 dark:text-zinc-400">
                        {t(
                            'Visitors see a download button once a store has a link. Raise a build number only after that store has published it: phones with an older build are asked to update.',
                        )}
                    </p>
                    {rows.map(({ url, build, label }) => (
                        <div key={url} className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_10rem]">
                            <TextField
                                id={`member_app_${url}`}
                                label={t('{store} link', { store: label })}
                                type="url"
                                placeholder="https://"
                                disabled={!editable}
                                value={form.data[url]}
                                onChange={(e) => form.setData(url, e.target.value)}
                                error={form.errors[url]}
                            />
                            <TextField
                                id={`member_app_${build}`}
                                label={t('Newest build')}
                                type="number"
                                min={0}
                                disabled={!editable}
                                value={form.data[build] || ''}
                                onChange={(e) => form.setData(build, Number(e.target.value))}
                                error={form.errors[build]}
                            />
                        </div>
                    ))}
                </CardContent>
            </Card>
            {editable ? (
                <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
            ) : null}
        </form>
    );
}
