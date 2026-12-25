import { Link, useForm } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { DateField, SelectField, SwitchField, TextareaField, TextField } from '@/components/form-fields';
import { MarkdownField } from '@/components/markdown-field';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { localInputToUTC, useTimezone, utcToLocalInput } from '@/lib/timezone';
import type { Article, ArticleCategory } from '@/types';

export default function ArticleForm({
    article,
    media_urls = {},
    categories = [],
    watermarks = false,
}: {
    article: Article | null;
    media_urls?: Record<string, string>;
    categories?: ArticleCategory[];
    /** The plan includes media protection, so images can be stamped. */
    watermarks?: boolean;
}) {
    const t = useT();
    const timezone = useTimezone();
    const title = article ? t('Edit article') : t('New article');
    const form = useForm({
        title: article?.title ?? '',
        body: article?.body ?? '',
        published: article?.published ?? false,
        published_at: article?.published_at ?? '',
        watermark_images: article?.watermark_images ?? false,
        seo_title: article?.seo_title ?? '',
        seo_description: article?.seo_description ?? '',
        hide_from_search: article?.hide_from_search ?? false,
        unlisted: article?.unlisted ?? false,
        category_id: article?.category_id ? String(article.category_id) : '',
    });
    useUnsavedChanges(form.isDirty && !form.processing);
    const [seoOpen, setSeoOpen] = useState(
        Boolean(article?.seo_title || article?.seo_description || article?.hide_from_search || article?.unlisted),
    );

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            category_id: data.category_id ? Number(data.category_id) : null,
            published_at: data.published_at || null,
        }));
        if (article) form.put(`/admin/articles/${article.id}`);
        else form.post('/admin/articles');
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
                        {categories.length > 0 ? (
                            <SelectField
                                id="category_id"
                                label={t('Category')}
                                value={form.data.category_id}
                                onChange={(value) => form.setData('category_id', value)}
                                options={[
                                    { value: '', label: t('Uncategorized') },
                                    ...categories.map((c) => ({ value: String(c.id), label: c.name })),
                                ]}
                                allowEmpty
                                error={form.errors.category_id}
                            />
                        ) : null}
                        <MarkdownField
                            id="body"
                            label={t('Body')}
                            rows={16}
                            value={form.data.body}
                            onChange={(value) => form.setData('body', value)}
                            error={form.errors.body}
                            mediaUrls={media_urls}
                            mediaSource="article"
                            imageTitle={form.data.title}
                        />
                        <label className="flex items-center gap-2 text-sm">
                            <input
                                type="checkbox"
                                checked={form.data.published}
                                onChange={(e) => form.setData('published', e.target.checked)}
                            />
                            {t('Published')}
                        </label>
                        {form.data.published ? (
                            <div className="max-w-xs">
                                <DateField
                                    id="published_at"
                                    label={t('Publish time')}
                                    time
                                    required={Boolean(article?.published_at)}
                                    placeholder={t('When saved')}
                                    value={
                                        form.data.published_at ? utcToLocalInput(timezone, form.data.published_at) : ''
                                    }
                                    onChange={(value) =>
                                        form.setData('published_at', value ? localInputToUTC(timezone, value) : '')
                                    }
                                    error={form.errors.published_at}
                                />
                            </div>
                        ) : null}
                        {watermarks ? (
                            <label className="flex items-center gap-2 text-sm">
                                <input
                                    type="checkbox"
                                    checked={form.data.watermark_images}
                                    onChange={(e) => form.setData('watermark_images', e.target.checked)}
                                />
                                {t('Watermark images')}
                                <span className="text-zinc-500 dark:text-zinc-400">
                                    {t('Readers get stamped copies; the originals stay unchanged.')}
                                </span>
                            </label>
                        ) : null}
                        <details
                            open={seoOpen || Boolean(form.errors.seo_title || form.errors.seo_description)}
                            onToggle={(e) => setSeoOpen(e.currentTarget.open)}
                            className="rounded-lg border border-zinc-200 dark:border-zinc-800"
                        >
                            <summary className="cursor-pointer px-4 py-3 text-sm font-medium">
                                {t('Search engines')}
                            </summary>
                            <div className="space-y-4 px-4 pt-1 pb-4">
                                <TextField
                                    id="seo_title"
                                    label={t('Search title')}
                                    maxLength={200}
                                    placeholder={form.data.title}
                                    value={form.data.seo_title}
                                    onChange={(e) => form.setData('seo_title', e.target.value)}
                                    error={form.errors.seo_title}
                                />
                                <TextareaField
                                    id="seo_description"
                                    label={t('Search description')}
                                    hint={t('Leave empty to use the start of the body.')}
                                    rows={3}
                                    maxLength={250}
                                    value={form.data.seo_description}
                                    onChange={(e) => form.setData('seo_description', e.target.value)}
                                    error={form.errors.seo_description}
                                />
                                <SwitchField
                                    id="hide_from_search"
                                    label={t('Keep out of search engines')}
                                    checked={form.data.hide_from_search}
                                    onCheckedChange={(checked) => form.setData('hide_from_search', checked)}
                                />
                                <SwitchField
                                    id="unlisted"
                                    label={t('Leave out of the article list')}
                                    description={t('Opens only by its link, such as terms or a privacy policy.')}
                                    checked={form.data.unlisted}
                                    onCheckedChange={(checked) => form.setData('unlisted', checked)}
                                />
                            </div>
                        </details>
                        <div className="flex gap-2">
                            <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                            <Button asChild variant="outline">
                                <Link href="/admin/articles">{t('Cancel')}</Link>
                            </Button>
                        </div>
                    </form>
                </CardContent>
            </Card>
        </Page>
    );
}
