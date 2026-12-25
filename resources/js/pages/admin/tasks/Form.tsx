import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { DateField, SelectField, TextareaField, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';

type Task = {
    id: number;
    title: string;
    description?: string | null;
    status: string;
    due_at?: string | null;
};

export default function TaskForm({ task }: { task: Task | null }) {
    const t = useT();
    const title = task ? t('Edit task') : t('New task');
    const form = useForm({
        title: task?.title ?? '',
        description: task?.description ?? '',
        status: task?.status ?? 'open',
        due_at: task?.due_at ? task.due_at.slice(0, 10) : '',
    });
    useUnsavedChanges(form.isDirty && !form.processing);

    function submit(event: FormEvent) {
        event.preventDefault();
        if (task) form.put(`/admin/tasks/${task.id}`);
        else form.post('/admin/tasks');
    }

    return (
        <Page title={title}>
            <Card>
                <CardContent className="p-6">
                    <form className="max-w-2xl space-y-4" onSubmit={submit}>
                        <TextField
                            id="title"
                            label={t('Title')}
                            required
                            value={form.data.title}
                            onChange={(e) => form.setData('title', e.target.value)}
                            error={form.errors.title}
                        />
                        <TextareaField
                            id="description"
                            label={t('Description')}
                            rows={6}
                            value={form.data.description}
                            onChange={(e) => form.setData('description', e.target.value)}
                            error={form.errors.description}
                        />
                        <SelectField
                            id="status"
                            label={t('Status')}
                            value={form.data.status}
                            onChange={(value) => form.setData('status', value)}
                            options={[
                                { value: 'open', label: t('open') },
                                { value: 'doing', label: t('doing') },
                                { value: 'done', label: t('done') },
                            ]}
                            error={form.errors.status}
                        />
                        <DateField
                            id="due_at"
                            label={t('Due')}
                            value={form.data.due_at}
                            onChange={(value) => form.setData('due_at', value)}
                            error={form.errors.due_at}
                        />
                        <div className="flex gap-2">
                            <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                            <Button asChild variant="outline">
                                <Link href="/admin/tasks">{t('Cancel')}</Link>
                            </Button>
                        </div>
                    </form>
                </CardContent>
            </Card>
        </Page>
    );
}
