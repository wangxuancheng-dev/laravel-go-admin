import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { FieldError, SwitchField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';

export default function ApprovalSettings({ required }: { required: boolean }) {
    const t = useT();
    const can = useCan();
    const base = useBase();
    const editable = can('settings.manage') && can('security.manage');
    const form = useForm({ required });
    useUnsavedChanges(form.isDirty && !form.processing);

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put(`${base}/settings/approvals`, { preserveScroll: true, onSuccess: () => form.setDefaults() });
    }

    return (
        <form className="mt-6 space-y-6" onSubmit={submit}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('Approvals')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    <SwitchField
                        id="approvals_required"
                        label={t('Require a second person')}
                        description={
                            base.startsWith('/platform')
                                ? t('Wallet adjustments and withdrawals wait until another operator approves them.')
                                : t('Refunds wait until another person approves them.')
                        }
                        disabled={!editable}
                        checked={form.data.required}
                        onCheckedChange={(checked) => form.setData('required', checked)}
                    />
                    <FieldError message={form.errors.required} />
                </CardContent>
            </Card>
            {editable ? (
                <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
            ) : null}
        </form>
    );
}
