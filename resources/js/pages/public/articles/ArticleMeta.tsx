import { Link } from '@inertiajs/react';

import { intlOf, useLocale } from '@/lib/i18n';
import { useTimezone } from '@/lib/timezone';
import { cn } from '@/lib/utils';

export type PublicCategory = { name: string; slug: string };

export type PublicArticle = {
    title: string;
    slug: string;
    excerpt: string;
    category: PublicCategory | null;
    created_at: string;
};

/** An article's date and category. */
export function ArticleMeta({ article, className }: { article: PublicArticle; className?: string }) {
    const locale = useLocale();
    const timeZone = useTimezone();
    return (
        <p className={cn('flex flex-wrap gap-x-3 text-sm text-muted-foreground', className)}>
            <time dateTime={article.created_at}>
                {new Date(article.created_at).toLocaleDateString(intlOf(locale), { timeZone, dateStyle: 'long' })}
            </time>
            {article.category ? (
                <Link href={`/articles?category=${article.category.slug}`} className="hover:text-foreground">
                    {article.category.name}
                </Link>
            ) : null}
        </p>
    );
}
