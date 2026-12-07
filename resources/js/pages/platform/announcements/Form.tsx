import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { TextareaField, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import type { Announcement } from '@/types';

export default function PlatformAnnouncementForm({ announcement }: { announcement: Announcement | null }) {
    const t = useT();
    const title = announcement ? t('Edit announcement') : t('New announcement');
    const form = useForm({
        title: announcement?.title ?? '',
        body: announcement?.body ?? '',
        published: announcement ? announcement.published_at !== null : false,
        pinned: announcement ? announcement.pinned_at !== null : false,
    });
    useUnsavedChanges(form.isDirty && !form.processing);

    function submit(event: FormEvent) {
        event.preventDefault();
        if (announcement) form.put(`/platform/announcements/${announcement.id}`);
        else form.post('/platform/announcements');
    }

    return (
        <Page title={title}>
            <Card>
                <CardContent className="p-6">
                    <form className="max-w-4xl space-y-4" onSubmit={submit}>
                        <TextField
                            id="title"
                            label={t('Title')}
                            required
                            value={form.data.title}
                            onChange={(e) => form.setData('title', e.target.value)}
                            error={form.errors.title}
                        />
                        <div className="space-y-1">
                            <TextareaField
                                id="body"
                                label={t('Body')}
                                rows={12}
                                value={form.data.body}
                                onChange={(e) => form.setData('body', e.target.value)}
                                error={form.errors.body}
                            />
                            <p className="text-xs text-zinc-500 dark:text-zinc-400">
                                {t('Markdown. Workspace media library images can’t be used here.')}
                            </p>
                        </div>
                        <label className="flex items-center gap-2 text-sm">
                            <input
                                type="checkbox"
                                checked={form.data.published}
                                onChange={(e) => form.setData('published', e.target.checked)}
                            />
                            {t('Published')}
                            <span className="text-zinc-500 dark:text-zinc-400">
                                {t('Publishing copies it into every workspace and notifies their users.')}
                            </span>
                        </label>
                        <label className="flex items-center gap-2 text-sm">
                            <input
                                type="checkbox"
                                checked={form.data.pinned}
                                onChange={(e) => form.setData('pinned', e.target.checked)}
                            />
                            {t('Pinned')}
                        </label>
                        <div className="flex gap-2">
                            <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                            <Button asChild variant="outline">
                                <Link href="/platform/announcements">{t('Cancel')}</Link>
                            </Button>
                        </div>
                    </form>
                </CardContent>
            </Card>
        </Page>
    );
}
