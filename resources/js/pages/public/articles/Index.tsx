import { Link } from '@inertiajs/react';

import { Pagination } from '@/components/pagination';
import { SiteShell } from '@/components/site-shell';
import { useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';
import type { Paginator } from '@/types';

import { ArticleMeta, type PublicArticle, type PublicCategory } from './ArticleMeta';

export default function ArticlesIndex({
    articles,
    categories,
    category,
}: {
    articles: Paginator<PublicArticle>;
    categories: PublicCategory[];
    category: string;
}) {
    const t = useT();
    const tabs = [{ name: t('All'), slug: '' }, ...categories];
    return (
        <SiteShell className="max-w-3xl">
            <h1 className="text-3xl font-semibold tracking-tight">{t('Articles')}</h1>
            {categories.length > 0 ? (
                <nav aria-label={t('Categories')} className="mt-5 flex flex-wrap gap-2">
                    {tabs.map((tab) => (
                        <Link
                            key={tab.slug}
                            href={tab.slug ? `/articles?category=${tab.slug}` : '/articles'}
                            aria-current={tab.slug === category ? 'page' : undefined}
                            className={cn(
                                'rounded-full px-3 py-1 text-sm transition-colors',
                                tab.slug === category
                                    ? 'bg-primary text-primary-foreground'
                                    : 'bg-zinc-900/5 text-muted-foreground hover:text-foreground dark:bg-white/10',
                            )}
                        >
                            {tab.name}
                        </Link>
                    ))}
                </nav>
            ) : null}
            {articles.data.length === 0 ? (
                <p className="mt-10 text-muted-foreground">{t('No articles.')}</p>
            ) : (
                <div className="my-6 divide-y divide-zinc-200/70 dark:divide-white/10">
                    {articles.data.map((article) => (
                        <article key={article.slug} className="py-6">
                            <h2 className="text-xl font-semibold tracking-tight">
                                <Link href={`/articles/${article.slug}`} className="hover:underline">
                                    {article.title}
                                </Link>
                            </h2>
                            <ArticleMeta article={article} className="mt-1.5" />
                            {article.excerpt ? (
                                <p className="mt-3 leading-relaxed text-zinc-600 dark:text-zinc-400">
                                    {article.excerpt}
                                </p>
                            ) : null}
                        </article>
                    ))}
                </div>
            )}
            <Pagination paginator={articles} />
        </SiteShell>
    );
}
