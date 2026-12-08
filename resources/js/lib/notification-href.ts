/** Console-relative path for a notice's full record, when one is known. */
export function notificationHref(item: { type: string; title: string; href?: string | null }): string | null {
    const stored = item.href?.trim();
    if (stored?.startsWith('/') && !stored.startsWith('//')) {
        return stored;
    }
    // Older announcement notices had no href; open the matching list filter.
    if (item.type === 'announcement.published') {
        const q = item.title.trim();
        return q ? `/announcements?q=${encodeURIComponent(q)}` : '/announcements';
    }
    return null;
}
