import { Link, router } from '@inertiajs/react';
import { Pin } from 'lucide-react';

import { MarkdownPreview } from '@/components/markdown-preview';
import { Page } from '@/components/page';
import { RecordActions } from '@/components/record-actions';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { DropdownMenuItem } from '@/components/ui/dropdown-menu';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import type { Announcement } from '@/types';

export default function AnnouncementShow({
    announcement,
    media_urls: mediaUrls = {},
}: {
    announcement: Announcement;
    media_urls?: Record<string, string>;
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const can = useCan();
    const { busy, run } = useVisitLock();
    const published = announcement.published_at !== null;
    const own = !announcement.platform_id;
    const byline = [announcement.author?.name, formatDateTime(announcement.published_at ?? announcement.created_at)]
        .filter(Boolean)
        .join(' · ');

    return (
        <Page
            title={announcement.title}
            actions={
                <div className="flex items-center gap-2">
                    <Button asChild variant="outline">
                        <Link href="/admin/announcements">{t('Back to list')}</Link>
                    </Button>
                    <RecordActions
                        href={`/admin/announcements/${announcement.id}`}
                        name={announcement.title}
                        canEdit={can('announcements.update') && own}
                        canDelete={can('announcements.delete')}
                    >
                        {can('announcements.update') && own && (
                            <DropdownMenuItem
                                disabled={busy}
                                onSelect={() =>
                                    run((opts) =>
                                        announcement.pinned_at
                                            ? router.delete(`/admin/announcements/${announcement.id}/pin`, opts)
                                            : router.post(`/admin/announcements/${announcement.id}/pin`, {}, opts),
                                    )
                                }
                            >
                                {announcement.pinned_at ? t('Unpin') : t('Pin')}
                            </DropdownMenuItem>
                        )}
                    </RecordActions>
                </div>
            }
        >
            <Card>
                <CardContent className="space-y-4 p-6">
                    <div className="space-y-1">
                        <div className="flex flex-wrap items-center gap-2">
                            {announcement.pinned_at && (
                                <Pin className="h-4 w-4 text-zinc-500 dark:text-zinc-400" aria-label={t('Pinned')} />
                            )}
                            <h1 className="text-xl font-semibold tracking-tight">{announcement.title}</h1>
                            {!published && <Badge variant="secondary">{t('Draft')}</Badge>}
                            {!own && <Badge variant="outline">{t('Platform')}</Badge>}
                        </div>
                        <p className="text-xs text-zinc-500 dark:text-zinc-400">{byline}</p>
                    </div>
                    <MarkdownPreview value={announcement.body} mediaUrls={mediaUrls} />
                </CardContent>
            </Card>
        </Page>
    );
}
