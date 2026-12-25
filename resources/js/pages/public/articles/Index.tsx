import { Link } from '@inertiajs/react';

import { Pagination } from '@/components/pagination';
import { SiteShell } from '@/components/site-shell';
import { useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';
import type { Paginator } from '@/types';

import { ArticleList } from './ArticleList';
import type { PublicArticle, PublicCategory } from './ArticleMeta';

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
    const tabs = [{ id: '', name: t('All') }, ...categories.map(({ id, name }) => ({ id: String(id), name }))];
    return (
        <SiteShell className="max-w-3xl">
            <h1 className="text-3xl font-semibold tracking-tight">{t('Articles')}</h1>
            {categories.length > 0 ? (
                <nav aria-label={t('Categories')} className="mt-5 flex flex-wrap gap-2">
                    {tabs.map((tab) => (
                        <Link
                            key={tab.id}
                            href={tab.id ? `/articles?category=${tab.id}` : '/articles'}
                            aria-current={tab.id === category ? 'page' : undefined}
                            className={cn(
                                'rounded-full px-3 py-1 text-sm transition-colors',
                                tab.id === category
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
                <div className="my-6">
                    <ArticleList articles={articles.data} />
                </div>
            )}
            <Pagination paginator={articles} />
        </SiteShell>
    );
}
