import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Page } from '@/components/page';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';

type Dictionary = {
    id: number;
    code: string;
    name: string;
    description?: string | null;
};

export default function DictionaryForm({ dictionary }: { dictionary: Dictionary | null }) {
    const t = useT();
    const base = useBase();
    const form = useForm({
        code: dictionary?.code ?? '',
        name: dictionary?.name ?? '',
        description: dictionary?.description ?? '',
    });
    useUnsavedChanges(form.isDirty && !form.processing);

    function submit(event: FormEvent) {
        event.preventDefault();
        if (dictionary) form.put(`${base}/dictionaries/${dictionary.id}`);
        else form.post(`${base}/dictionaries`);
    }

    return (
        <Page title={dictionary ? t('Edit dictionary') : t('New dictionary')}>
            <Card>
                <CardContent className="p-6">
                    <form className="max-w-xl space-y-4" onSubmit={submit}>
                        <TextField
                            id="code"
                            label={t('Code')}
                            required
                            value={form.data.code}
                            onChange={(e) => form.setData('code', e.target.value)}
                            error={form.errors.code}
                            hint={t('Stable key used by APIs, e.g. user_status')}
                        />
                        <TextField
                            id="name"
                            label={t('Name')}
                            required
                            value={form.data.name}
                            onChange={(e) => form.setData('name', e.target.value)}
                            error={form.errors.name}
                        />
                        <TextField
                            id="description"
                            label={t('Description')}
                            value={form.data.description}
                            onChange={(e) => form.setData('description', e.target.value)}
                            error={form.errors.description}
                        />
                        <div className="flex gap-2">
                            <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                            <Button asChild variant="outline">
                                <Link
                                    href={dictionary ? `${base}/dictionaries/${dictionary.id}` : `${base}/dictionaries`}
                                >
                                    {t('Cancel')}
                                </Link>
                            </Button>
                        </div>
                    </form>
                </CardContent>
            </Card>
        </Page>
    );
}
