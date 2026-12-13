/** Console-relative path for a notice's full record, when it has one. */
export function notificationHref(item: { href?: string | null }): string | null {
    const stored = item.href?.trim();
    return stored?.startsWith('/') && !stored.startsWith('//') ? stored : null;
}
