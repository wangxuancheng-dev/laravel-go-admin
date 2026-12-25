import { Link } from '@inertiajs/react';
import { ChevronLeft } from 'lucide-react';

import { MarkdownPreview } from '@/components/markdown-preview';
import { SiteShell } from '@/components/site-shell';
import { useT } from '@/lib/i18n';

import { ArticleMeta, type PublicArticle } from './ArticleMeta';

export default function ArticleShow({ article, body }: { article: PublicArticle; body: string }) {
    const t = useT();
    return (
        <SiteShell className="max-w-3xl">
            <Link
                href="/articles"
                className="inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground"
            >
                <ChevronLeft className="size-4" /> {t('Articles')}
            </Link>
            <article className="mt-6">
                <h1 className="text-3xl font-semibold tracking-tight text-balance sm:text-4xl">{article.title}</h1>
                <ArticleMeta article={article} className="mt-3" />
                <MarkdownPreview value={body} className="mt-8 text-base" />
            </article>
        </SiteShell>
    );
}
