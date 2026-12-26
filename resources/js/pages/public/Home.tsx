import { Link, usePage } from '@inertiajs/react';

import { InstallAppButton } from '@/components/install-app-button';
import { SiteShell } from '@/components/site-shell';
import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';
import type { SharedProps } from '@/types';

import { ArticleList } from './articles/ArticleList';
import type { PublicArticle } from './articles/ArticleMeta';

export default function Home({ latest_articles: articles = [] }: { latest_articles?: PublicArticle[] }) {
    const { name, member_auth } = usePage<SharedProps>().props;
    const t = useT();
    const links: { href: string; label: string }[] = [];
    if (member_auth?.member) {
        links.push({ href: '/members/orders', label: t('My orders') });
        links.push({ href: '/members/account', label: t('My account') });
    } else if (member_auth?.enabled) {
        links.push({ href: '/members/login', label: t('Sign in') });
        links.push({ href: '/members/register', label: t('Create account') });
    }

    return (
        <SiteShell className="flex flex-col items-center justify-center">
            <h1 className="text-center text-4xl font-semibold tracking-tight text-balance sm:text-5xl">
                {t('Welcome to {name}', { name })}
            </h1>
            <div className="mt-8 flex flex-wrap justify-center gap-3">
                {links.map(({ href, label }, i) => (
                    <Button key={href} asChild size="lg" variant={i === 0 ? 'default' : 'outline'}>
                        <Link href={href}>{label}</Link>
                    </Button>
                ))}
                <InstallAppButton size="lg" />
            </div>
            {articles.length > 0 ? (
                <section className="mt-16 w-full max-w-3xl">
                    <div className="flex items-baseline justify-between border-b border-zinc-200/70 pb-3 dark:border-white/10">
                        <p className="font-semibold">{t('Latest articles')}</p>
                        <Link href="/articles" className="text-sm text-muted-foreground hover:text-foreground">
                            {t('View all')}
                        </Link>
                    </div>
                    <ArticleList articles={articles} />
                </section>
            ) : null}
        </SiteShell>
    );
}
