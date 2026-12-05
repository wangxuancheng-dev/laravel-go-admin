import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { DateField, TextareaField, TextField } from '@/components/form-fields';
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
        if (task) form.put(`/tasks/${task.id}`);
        else form.post('/tasks');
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
                        <div className="space-y-2">
                            <label htmlFor="status" className="text-sm font-medium">
                                {t('Status')}
                            </label>
                            <select
                                id="status"
                                className="flex h-10 w-full rounded-md border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900 px-3 text-sm"
                                value={form.data.status}
                                onChange={(e) => form.setData('status', e.target.value)}
                            >
                                <option value="open">{t('open')}</option>
                                <option value="doing">{t('doing')}</option>
                                <option value="done">{t('done')}</option>
                            </select>
                            {form.errors.status ? (
                                <p role="alert" className="text-sm text-red-600">
                                    {t(form.errors.status)}
                                </p>
                            ) : null}
                        </div>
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
                                <Link href="/tasks">{t('Cancel')}</Link>
                            </Button>
                        </div>
                    </form>
                </CardContent>
            </Card>
        </Page>
    );
}
