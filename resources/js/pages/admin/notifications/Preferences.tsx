import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';

type Pref = { event: string; mail: boolean; in_app: boolean };

export default function NotificationPreferences({ preferences }: { preferences: Pref[]; events: string[] }) {
    const t = useT();
    const base = useBase();

    return (
        <Page title={t('Notification preferences')}>
            <div className="max-w-xl space-y-4">
                {preferences.map((pref) => (
                    <PrefCard key={pref.event} pref={pref} base={base} />
                ))}
            </div>
        </Page>
    );
}

function PrefCard({ pref, base }: { pref: Pref; base: string }) {
    const t = useT();
    const form = useForm({
        event: pref.event,
        mail: pref.mail,
        in_app: pref.in_app,
    });
    useUnsavedChanges(form.isDirty && !form.processing);

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put(`${base}/notifications/preferences`, { onSuccess: () => form.setDefaults() });
    }

    return (
        <Card>
            <CardHeader>
                <CardTitle className="text-base">{t(pref.event)}</CardTitle>
                <CardDescription>{t('Choose how you want to be notified.')}</CardDescription>
            </CardHeader>
            <CardContent>
                <form className="flex flex-wrap items-center gap-4" onSubmit={submit}>
                    <label className="flex items-center gap-2 text-sm">
                        <input
                            type="checkbox"
                            checked={form.data.in_app}
                            onChange={(e) => form.setData('in_app', e.target.checked)}
                        />
                        {t('In-app')}
                    </label>
                    <label className="flex items-center gap-2 text-sm">
                        <input
                            type="checkbox"
                            checked={form.data.mail}
                            onChange={(e) => form.setData('mail', e.target.checked)}
                        />
                        {t('Email')}
                    </label>
                    <Button size="sm" disabled={form.processing}>
                        {t('Save')}
                    </Button>
                </form>
            </CardContent>
        </Card>
    );
}
