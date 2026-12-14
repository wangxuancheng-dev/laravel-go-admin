import { Link, router, usePage } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';
import type { CursorPaginator, ListTotal, Paginator, SharedProps } from '@/types';

/** `total` is a cursor list's separately counted matches; undefined while a deferred count loads. */
export function Pagination<T>({
    paginator,
    total,
}: {
    paginator: Paginator<T> | CursorPaginator<T>;
    total?: ListTotal;
}) {
    return 'links' in paginator ? (
        <NumberedPagination paginator={paginator} />
    ) : (
        <CursorPagination paginator={paginator} total={total} />
    );
}

/** Previous and next only: cursor lists never skip rows, so they can't jump to a page. */
function CursorPagination<T>({ paginator, total }: { paginator: CursorPaginator<T>; total?: ListTotal }) {
    const t = useT();
    const paged = Boolean(paginator.prev_page_url || paginator.next_page_url);
    if (!paged && total === undefined) return null;

    return (
        <div className="flex items-center justify-between gap-3">
            <p className="text-sm text-zinc-500 dark:text-zinc-400">
                {total === undefined
                    ? null
                    : typeof total === 'number'
                      ? t('{total} total', { total })
                      : t(total.more ? '{total}+ total' : '{total} total', { total: total.count.toLocaleString() })}
            </p>
            {paged ? (
                <div className="flex gap-2">
                    <PageLink href={paginator.prev_page_url}>{t('Previous')}</PageLink>
                    <PageLink href={paginator.next_page_url}>{t('Next')}</PageLink>
                </div>
            ) : null}
        </div>
    );
}

function NumberedPagination<T>({ paginator }: { paginator: Paginator<T> }) {
    const t = useT();
    const { max_offset_rows } = usePage<SharedProps>().props;
    const [jump, setJump] = useState('');
    if (paginator.last_page <= 1) return null;

    // The server clamps deeper pages, so links past the cap are hidden.
    const reachable = Math.max(1, Math.min(paginator.last_page, Math.floor(max_offset_rows / paginator.per_page)));
    const capped = reachable < paginator.last_page;
    const numbers = paginator.links.slice(1, -1).filter((link) => !link.page || link.page <= reachable);
    while (numbers.length > 0 && !numbers[numbers.length - 1].url) numbers.pop();

    function goTo(event: FormEvent) {
        event.preventDefault();
        const page = Math.min(Math.max(Number(jump) || 1, 1), reachable);
        const url = new URL(window.location.href);
        url.searchParams.set('page', String(page));
        router.get(url.pathname + url.search, {}, { preserveScroll: true, preserveState: true });
        setJump('');
    }

    return (
        <div className="space-y-2">
            <div className="flex flex-wrap items-center justify-between gap-3">
                <p className="text-sm text-zinc-500 dark:text-zinc-400">
                    {t('Page {page} of {pages} · {total} total', {
                        page: paginator.current_page,
                        pages: paginator.last_page,
                        total: paginator.total,
                    })}
                </p>
                <nav aria-label={t('Pagination')} className="flex flex-wrap items-center gap-1">
                    <PageLink href={paginator.prev_page_url}>{t('Previous')}</PageLink>
                    {numbers.map((link, index) =>
                        link.url && link.page ? (
                            <Button
                                key={link.page}
                                asChild
                                size="sm"
                                variant={link.active ? 'default' : 'outline'}
                                className={cn('hidden min-w-9 sm:inline-flex', link.active && 'pointer-events-none')}
                            >
                                <Link href={link.url} preserveScroll aria-current={link.active ? 'page' : undefined}>
                                    {link.page}
                                </Link>
                            </Button>
                        ) : (
                            <span
                                key={`gap-${index}`}
                                className="hidden px-1 text-sm text-zinc-400 sm:inline dark:text-zinc-500"
                            >
                                …
                            </span>
                        ),
                    )}
                    <PageLink href={paginator.current_page < reachable ? paginator.next_page_url : null}>
                        {t('Next')}
                    </PageLink>
                    {reachable > 7 ? (
                        <form className="ml-2 flex items-center gap-1" onSubmit={goTo}>
                            <Input
                                aria-label={t('Go to page')}
                                type="number"
                                min={1}
                                max={reachable}
                                value={jump}
                                onChange={(event) => setJump(event.target.value)}
                                placeholder={t('Page')}
                                className="h-8 w-20"
                            />
                            <Button type="submit" size="sm" variant="outline" disabled={!jump}>
                                {t('Go')}
                            </Button>
                        </form>
                    ) : null}
                </nav>
            </div>
            {capped ? (
                <p className="text-right text-xs text-zinc-500 dark:text-zinc-400">
                    {t('Only the first {pages} pages can be opened. Narrow the filters to find older records.', {
                        pages: reachable,
                    })}
                </p>
            ) : null}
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
