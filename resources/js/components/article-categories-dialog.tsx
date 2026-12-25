import { router, useForm } from '@inertiajs/react';
import { ArrowDown, ArrowUp, Trash2 } from 'lucide-react';
import { useState, type FormEvent, type KeyboardEvent } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { FieldError } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { useT } from '@/lib/i18n';
import type { ArticleCategory } from '@/types';

/** Create, rename, order and delete article categories. */
export function ArticleCategoriesDialog({
    categories,
    open,
    onOpenChange,
}: {
    categories: ArticleCategory[];
    open: boolean;
    onOpenChange: (open: boolean) => void;
}) {
    const t = useT();
    const confirm = useConfirm();
    const form = useForm({ name: '' });
    const [drafts, setDrafts] = useState<Record<number, string>>({});
    const [errors, setErrors] = useState<Record<number, string>>({});

    function create(event: FormEvent) {
        event.preventDefault();
        form.post('/admin/article-categories', {
            preserveScroll: true,
            onSuccess: () => form.reset(),
        });
    }

    function save(category: ArticleCategory) {
        const name = drafts[category.id];
        if (name === undefined || name === category.name) return;
        router.put(
            `/admin/article-categories/${category.id}`,
            { name },
            {
                preserveScroll: true,
                onSuccess: () => setErrors((prev) => ({ ...prev, [category.id]: '' })),
                onError: (errs) => setErrors((prev) => ({ ...prev, [category.id]: errs.name ?? '' })),
            },
        );
    }

    function move(index: number, by: -1 | 1) {
        const ids = categories.map((c) => c.id);
        [ids[index], ids[index + by]] = [ids[index + by], ids[index]];
        router.put('/admin/article-categories/order', { ids }, { preserveScroll: true });
    }

    async function destroy(category: ArticleCategory) {
        const ok = await confirm({
            title: t('Delete category "{name}"?', { name: category.name }),
            description: t('Its articles stay, uncategorized.'),
            confirmLabel: t('Delete'),
            destructive: true,
        });
        if (ok) router.delete(`/admin/article-categories/${category.id}`, { preserveScroll: true });
    }

    const submitOnEnter = (category: ArticleCategory) => (event: KeyboardEvent) => {
        if (event.key === 'Enter') {
            event.preventDefault();
            save(category);
        }
    };

    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent className="sm:max-w-xl" aria-describedby={undefined}>
                <DialogTitle>{t('Categories')}</DialogTitle>
                <form onSubmit={create} className="space-y-1.5">
                    <div className="flex gap-2">
                        <Input
                            value={form.data.name}
                            onChange={(e) => form.setData('name', e.target.value)}
                            placeholder={t('New category name')}
                            aria-label={t('New category name')}
                            maxLength={100}
                        />
                        <Button type="submit" disabled={form.processing || !form.data.name.trim()}>
                            {t('Create')}
                        </Button>
                    </div>
                    <FieldError message={form.errors.name} />
                </form>
                {categories.length > 0 ? (
                    <ul className="max-h-80 space-y-2 overflow-y-auto">
                        {categories.map((category, index) => (
                            <li key={category.id} className="space-y-1">
                                <div className="flex items-center gap-1.5">
                                    <Input
                                        value={drafts[category.id] ?? category.name}
                                        onChange={(e) =>
                                            setDrafts((prev) => ({ ...prev, [category.id]: e.target.value }))
                                        }
                                        onBlur={() => save(category)}
                                        onKeyDown={submitOnEnter(category)}
                                        aria-label={t('Category name')}
                                        maxLength={100}
                                    />
                                    <span className="w-16 shrink-0 text-right text-xs text-zinc-500 dark:text-zinc-400">
                                        {t('{count} articles', { count: category.articles_count ?? 0 })}
                                    </span>
                                    <Button
                                        type="button"
                                        size="sm"
                                        variant="ghost"
                                        aria-label={t('Move up')}
                                        disabled={index === 0}
                                        onClick={() => move(index, -1)}
                                    >
                                        <ArrowUp className="h-4 w-4" />
                                    </Button>
                                    <Button
                                        type="button"
                                        size="sm"
                                        variant="ghost"
                                        aria-label={t('Move down')}
                                        disabled={index === categories.length - 1}
                                        onClick={() => move(index, 1)}
                                    >
                                        <ArrowDown className="h-4 w-4" />
                                    </Button>
                                    <Button
                                        type="button"
                                        size="sm"
                                        variant="ghost"
                                        aria-label={t('Delete')}
                                        onClick={() => destroy(category)}
                                    >
                                        <Trash2 className="h-4 w-4" />
                                    </Button>
                                </div>
                                <FieldError message={errors[category.id]} />
                            </li>
                        ))}
                    </ul>
                ) : null}
            </DialogContent>
        </Dialog>
    );
}
