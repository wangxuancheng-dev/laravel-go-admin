import { Link } from '@inertiajs/react';

import { intlOf, useLocale } from '@/lib/i18n';
import { useTimezone } from '@/lib/timezone';
import { cn } from '@/lib/utils';

export type PublicCategory = { id: number; name: string };

export type PublicArticle = {
    id: number;
    title: string;
    excerpt: string;
    category: PublicCategory | null;
    published_at: string;
};

/** An article's date and category. */
export function ArticleMeta({ article, className }: { article: PublicArticle; className?: string }) {
    const locale = useLocale();
    const timeZone = useTimezone();
    return (
        <p className={cn('flex flex-wrap gap-x-3 text-sm text-muted-foreground', className)}>
            <time dateTime={article.published_at}>
                {new Date(article.published_at).toLocaleDateString(intlOf(locale), { timeZone, dateStyle: 'long' })}
            </time>
            {article.category ? (
                <Link href={`/articles?category=${article.category.id}`} className="hover:text-foreground">
                    {article.category.name}
                </Link>
            ) : null}
        </p>
    );
}
