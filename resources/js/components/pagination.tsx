import { Link } from '@inertiajs/react';

import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';
import type { Paginator } from '@/types';

export function Pagination<T>({ paginator }: { paginator: Paginator<T> }) {
    const t = useT();
    if (paginator.last_page <= 1) {
        return null;
    }

    return (
        <div className="flex items-center justify-between gap-3">
            <p className="text-sm text-zinc-500">
                {t('Page {page} of {pages} · {total} total', {
                    page: paginator.current_page,
                    pages: paginator.last_page,
                    total: paginator.total,
                })}
            </p>
            <div className="flex gap-2">
                <PageLink href={paginator.prev_page_url}>{t('Previous')}</PageLink>
                <PageLink href={paginator.next_page_url}>{t('Next')}</PageLink>
            </div>
        </div>
    );
}

function PageLink({ href, children }: { href: string | null; children: string }) {
    if (!href) {
        return (
            <Button variant="outline" size="sm" disabled>
                {children}
            </Button>
        );
    }

    return (
        <Button variant="outline" size="sm" asChild>
            <Link href={href} preserveScroll>
                {children}
            </Link>
        </Button>
    );
}
