import { Link } from '@inertiajs/react';

import { ArticleMeta, type PublicArticle } from './ArticleMeta';

export function ArticleList({ articles }: { articles: PublicArticle[] }) {
    return (
        <div className="divide-y divide-zinc-200/70 dark:divide-white/10">
            {articles.map((article) => (
                <article key={article.id} className="py-6">
                    <h2 className="text-xl font-semibold tracking-tight">
                        <Link href={`/articles/${article.id}`} className="hover:underline">
                            {article.title}
                        </Link>
                    </h2>
                    <ArticleMeta article={article} className="mt-1.5" />
                    {article.excerpt ? (
                        <p className="mt-3 leading-relaxed text-zinc-600 dark:text-zinc-400">{article.excerpt}</p>
                    ) : null}
                </article>
            ))}
        </div>
    );
}
