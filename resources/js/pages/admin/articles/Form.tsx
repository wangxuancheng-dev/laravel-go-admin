import { Link, useForm } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { SelectField, TextField } from '@/components/form-fields';
import { MarkdownField } from '@/components/markdown-field';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { slugify } from '@/lib/utils';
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
    const title = article ? t('Edit article') : t('New article');
    const form = useForm({
        title: article?.title ?? '',
        slug: article?.slug ?? '',
        body: article?.body ?? '',
        published: article?.published ?? false,
        watermark_images: article?.watermark_images ?? false,
        category_id: article?.category_id ? String(article.category_id) : '',
    });
    useUnsavedChanges(form.isDirty && !form.processing);
    // A new article's slug follows its title until the user edits the slug.
    const [slugTouched, setSlugTouched] = useState(Boolean(article));

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({ ...data, category_id: data.category_id ? Number(data.category_id) : null }));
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
                            onChange={(e) =>
                                form.setData((data) => ({
                                    ...data,
                                    title: e.target.value,
                                    slug: slugTouched ? data.slug : slugify(e.target.value),
                                }))
                            }
                            error={form.errors.title}
                        />
                        <TextField
                            id="slug"
                            label={t('Slug')}
                            required
                            placeholder="my-first-article"
                            value={form.data.slug}
                            onChange={(e) => {
                                setSlugTouched(true);
                                form.setData('slug', e.target.value);
                            }}
                            error={form.errors.slug}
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
