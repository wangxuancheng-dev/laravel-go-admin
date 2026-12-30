import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { MultiComboboxField, SwitchField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';

type Privacy = { phone: boolean; email: boolean; account: boolean; exempt: number[] };

export default function PrivacySettings({
    privacy,
    accounts,
}: {
    privacy: Privacy;
    accounts: { id: number; name: string; email: string }[];
}) {
    const t = useT();
    const can = useCan();
    const base = useBase();
    const editable = can('settings.manage') && can('security.manage');
    const form = useForm<Privacy>(privacy);
    useUnsavedChanges(form.isDirty && !form.processing);
    const kinds = [
        { key: 'phone', label: t('Hide part of customers’ phone numbers') },
        { key: 'email', label: t('Hide part of customers’ emails') },
        { key: 'account', label: t('Hide part of customers’ bank accounts') },
    ] as const;

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put(`${base}/settings/privacy`, { preserveScroll: true, onSuccess: () => form.setDefaults() });
    }

    return (
        <form className="mt-6 space-y-6" onSubmit={submit}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('Privacy')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    {kinds.map(({ key, label }) => (
                        <SwitchField
                            key={key}
                            id={`mask_${key}`}
                            label={label}
                            disabled={!editable}
                            checked={form.data[key]}
                            onCheckedChange={(checked) => form.setData(key, checked)}
                        />
                    ))}
                    {form.data.phone || form.data.email || form.data.account ? (
                        <MultiComboboxField
                            id="privacy_exempt"
                            label={t('People who always see everything')}
                            hint={t(
                                'Others see part of it. With the "View masked personal data" permission they can show one at a time, and each look goes to the security log.',
                            )}
                            disabled={!editable}
                            options={accounts.map((a) => ({ value: String(a.id), label: `${a.name} · ${a.email}` }))}
                            value={form.data.exempt.map(String)}
                            onChange={(ids) => form.setData('exempt', ids.map(Number))}
                            error={form.errors.exempt}
                        />
                    ) : null}
                </CardContent>
            </Card>
            {editable ? (
                <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
            ) : null}
        </form>
    );
}
