import { Link, router } from '@inertiajs/react';
import { Pin } from 'lucide-react';

import { EmptyState } from '@/components/empty-state';
import { Combobox } from '@/components/combobox';
import { FilterField, ListFilters } from '@/components/list-filters';
import { MarkdownPreview } from '@/components/markdown-preview';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { RecordActions } from '@/components/record-actions';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { DropdownMenuItem } from '@/components/ui/dropdown-menu';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { listEmptyMessage, useListQuery } from '@/lib/list-query';
import { useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import type { Announcement, Paginator } from '@/types';

export default function AnnouncementsIndex({
    announcements,
    media_urls: mediaUrls = {},
    unread_count: unreadCount,
    q = '',
    status = '',
    source = '',
}: {
    announcements: Paginator<Announcement>;
    media_urls?: Record<string, string>;
    unread_count: number;
    q?: string;
    status?: string;
    source?: string;
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const can = useCan();
    const { busy, run } = useVisitLock();
    const canEdit = can('announcements.update');
    const canDelete = can('announcements.delete');
    const canManage = can('announcements.create') || canEdit || canDelete;
    const list = useListQuery('/admin/announcements', { q, status, source });

    return (
        <Page
            title={t('Announcements')}
            actions={
                <div className="flex items-center gap-2">
                    {unreadCount > 0 && (
                        <>
                            <Badge variant="success">{t('{count} unread', { count: unreadCount })}</Badge>
                            <Button
                                variant="outline"
                                disabled={busy}
                                onClick={() => run((opts) => router.post('/admin/announcements/read-all', {}, opts))}
                            >
                                {t('Mark all read')}
                            </Button>
                        </>
                    )}
                    {can('announcements.create') && (
                        <Button asChild>
                            <Link href="/admin/announcements/create">{t('New announcement')}</Link>
                        </Button>
                    )}
                </div>
            }
        >
            <div className="space-y-2">
                <ListFilters
                    list={list}
                    search="q"
                    searchPlaceholder={t('Title starts with…')}
                    showRefresh
                    fields={{
                        status: {
                            label: t('Status'),
                            display: (value) => (value === 'draft' ? t('Draft') : t('Unread')),
                        },
                        source: {
                            label: t('Source'),
                            display: (value) => (value === 'platform' ? t('Platform') : t('Workspace')),
                        },
                    }}
                >
                    <FilterField id="status" label={t('Status')}>
                        <Combobox
                            id="status"
                            className="h-8 min-h-8 w-full sm:w-40"
                            clearable
                            placeholder={t('All statuses')}
                            options={[
                                { value: 'unread', label: t('Unread') },
                                ...(canManage ? [{ value: 'draft', label: t('Draft') }] : []),
                            ]}
                            value={list.values.status}
                            onChange={(status) => list.set({ status })}
                        />
                    </FilterField>
                    <FilterField id="source" label={t('Source')}>
                        <Combobox
                            id="source"
                            className="h-8 min-h-8 w-full sm:w-40"
                            clearable
                            placeholder={t('All sources')}
                            options={[
                                { value: 'platform', label: t('Platform') },
                                { value: 'workspace', label: t('Workspace') },
                            ]}
                            value={list.values.source}
                            onChange={(source) => list.set({ source })}
                        />
                    </FilterField>
                </ListFilters>
                {announcements.data.length === 0 ? (
                    <EmptyState title={listEmptyMessage(t, list, { empty: t('No announcements.') })} />
                ) : (
                    announcements.data.map((announcement) => {
                        const published = announcement.published_at !== null;
                        const own = !announcement.platform_id;
                        const byline = [
                            announcement.author?.name,
                            formatDateTime(announcement.published_at ?? announcement.created_at),
                        ]
                            .filter(Boolean)
                            .join(' · ');
                        return (
                            <Card key={announcement.id}>
                                <CardContent className="space-y-3 p-6">
                                    <div className="flex items-start justify-between gap-3">
                                        <div className="min-w-0 space-y-1">
                                            <div className="flex flex-wrap items-center gap-2">
                                                {announcement.pinned_at && (
                                                    <Pin
                                                        className="h-4 w-4 text-zinc-500 dark:text-zinc-400"
                                                        aria-label={t('Pinned')}
                                                    />
                                                )}
                                                <h2 className="font-medium">
                                                    <Link
                                                        href={`/admin/announcements/${announcement.id}`}
                                                        className="hover:underline"
                                                    >
                                                        {announcement.title}
                                                    </Link>
                                                </h2>
                                                {published && !announcement.read && (
                                                    <Badge variant="success">{t('Unread')}</Badge>
                                                )}
                                                {!published && <Badge variant="secondary">{t('Draft')}</Badge>}
                                                {!own && <Badge variant="outline">{t('Platform')}</Badge>}
                                            </div>
                                            <p className="text-xs text-zinc-500 dark:text-zinc-400">{byline}</p>
                                        </div>
                                        <div className="flex shrink-0 items-center gap-2">
                                            {published && !announcement.read && (
                                                <Button
                                                    size="sm"
                                                    variant="outline"
                                                    disabled={busy}
                                                    onClick={() =>
                                                        run((opts) =>
                                                            router.post(
                                                                `/admin/announcements/${announcement.id}/read`,
                                                                {},
                                                                opts,
                                                            ),
                                                        )
                                                    }
                                                >
                                                    {t('Mark read')}
                                                </Button>
                                            )}
                                            <RecordActions
                                                href={`/admin/announcements/${announcement.id}`}
                                                name={announcement.title}
                                                canEdit={canEdit && own}
                                                canDelete={canDelete}
                                            >
                                                {canEdit && own && (
                                                    <DropdownMenuItem
                                                        disabled={busy}
                                                        onSelect={() =>
                                                            run((opts) =>
                                                                announcement.pinned_at
                                                                    ? router.delete(
                                                                          `/admin/announcements/${announcement.id}/pin`,
                                                                          opts,
                                                                      )
                                                                    : router.post(
                                                                          `/admin/announcements/${announcement.id}/pin`,
                                                                          {},
                                                                          opts,
                                                                      ),
                                                            )
                                                        }
                                                    >
                                                        {announcement.pinned_at ? t('Unpin') : t('Pin')}
                                                    </DropdownMenuItem>
                                                )}
                                            </RecordActions>
                                        </div>
                                    </div>
                                    <MarkdownPreview value={announcement.body} mediaUrls={mediaUrls} />
                                </CardContent>
                            </Card>
                        );
                    })
                )}
                <Pagination paginator={announcements} />
            </div>
        </Page>
    );
}
