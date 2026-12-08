import { Link, router } from '@inertiajs/react';
import { Pin } from 'lucide-react';

import { useConfirm } from '@/components/confirm-dialog';
import { EmptyState } from '@/components/empty-state';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import type { Announcement, Paginator } from '@/types';

export default function PlatformAnnouncementsIndex({ announcements }: { announcements: Paginator<Announcement> }) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const confirm = useConfirm();
    const can = useCan();
    const { busy, run, confirmThen } = useVisitLock();
    const manage = can('platform.announcements.manage');

    async function remove(announcement: Announcement) {
        await confirmThen(
            () =>
                confirm({
                    title: t('Delete the announcement "{name}"?', { name: announcement.title }),
                    description: t('Workspaces lose their copy of it.'),
                    confirmLabel: t('Delete'),
                    destructive: true,
                }),
            (opts) => router.delete(`/platform/announcements/${announcement.id}`, opts),
        );
    }

    return (
        <Page
            title={t('Announcements')}
            actions={
                manage ? (
                    <Button asChild>
                        <Link href="/platform/announcements/create">{t('New announcement')}</Link>
                    </Button>
                ) : undefined
            }
        >
            {announcements.data.length === 0 ? (
                <EmptyState title={t('No announcements.')} />
            ) : (
                <Card>
                    <CardContent className="overflow-x-auto overscroll-x-contain p-0">
                        <table className="w-full min-w-[40rem] text-sm">
                            <thead>
                                <tr className="text-left text-zinc-500 dark:text-zinc-400">
                                    <th className="px-4 py-3">{t('Title')}</th>
                                    <th className="px-4 py-3">{t('Status')}</th>
                                    <th className="px-4 py-3">{t('Author')}</th>
                                    <th className="px-4 py-3">{t('Updated')}</th>
                                    {manage ? <th className="px-4 py-3 text-right">{t('Actions')}</th> : null}
                                </tr>
                            </thead>
                            <tbody>
                                {announcements.data.map((announcement) => (
                                    <tr key={announcement.id} className="border-t border-zinc-100 dark:border-zinc-800">
                                        <td className="px-4 py-3">
                                            <span className="flex items-center gap-2">
                                                {announcement.pinned_at && (
                                                    <Pin
                                                        className="h-4 w-4 text-zinc-500 dark:text-zinc-400"
                                                        aria-label={t('Pinned')}
                                                    />
                                                )}
                                                {manage ? (
                                                    <Link
                                                        href={`/platform/announcements/${announcement.id}/edit`}
                                                        className="font-medium underline-offset-4 hover:underline"
                                                    >
                                                        {announcement.title}
                                                    </Link>
                                                ) : (
                                                    <span className="font-medium">{announcement.title}</span>
                                                )}
                                            </span>
                                        </td>
                                        <td className="px-4 py-3">
                                            <Badge variant={announcement.published_at ? 'success' : 'secondary'}>
                                                {announcement.published_at ? t('Published') : t('Draft')}
                                            </Badge>
                                        </td>
                                        <td className="px-4 py-3">{announcement.author?.name ?? '-'}</td>
                                        <td className="px-4 py-3">{formatDateTime(announcement.updated_at)}</td>
                                        {manage ? (
                                            <td className="px-4 py-3 text-right">
                                                <div className="flex justify-end gap-1">
                                                    <Button
                                                        variant="ghost"
                                                        size="sm"
                                                        disabled={busy}
                                                        onClick={() =>
                                                            run((opts) =>
                                                                announcement.pinned_at
                                                                    ? router.delete(
                                                                          `/platform/announcements/${announcement.id}/pin`,
                                                                          opts,
                                                                      )
                                                                    : router.post(
                                                                          `/platform/announcements/${announcement.id}/pin`,
                                                                          {},
                                                                          opts,
                                                                      ),
                                                            )
                                                        }
                                                    >
                                                        {announcement.pinned_at ? t('Unpin') : t('Pin')}
                                                    </Button>
                                                    <Button
                                                        variant="ghost"
                                                        size="sm"
                                                        disabled={busy}
                                                        onClick={() => remove(announcement)}
                                                    >
                                                        {t('Delete')}
                                                    </Button>
                                                </div>
                                            </td>
                                        ) : null}
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </CardContent>
                </Card>
            )}
            <Pagination paginator={announcements} />
        </Page>
    );
}
