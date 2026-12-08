import { Link, router, usePage } from '@inertiajs/react';
import { Bell } from 'lucide-react';
import { useEffect, useRef, useState, type CSSProperties } from 'react';
import { createPortal } from 'react-dom';

import { Button } from '@/components/ui/button';
import { requestJSON } from '@/lib/http';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { notificationHref } from '@/lib/notification-href';
import { toast } from '@/lib/toast';
import { cn, useBase } from '@/lib/utils';
import type { SharedProps } from '@/types';

type NotificationItem = {
    id: number;
    type?: string;
    title: string;
    body: string;
    href?: string | null;
    read_at: string | null;
    created_at: string;
};

const PREVIEW = 5;
const PANEL_WIDTH = 320;

// One EventSource for every mounted bell (header may remount across breakpoints).
let sharedSource: EventSource | null = null;
let sharedSourceBase = '';
let sharedSourceUsers = 0;
const unreadListeners = new Set<(count: number) => void>();

// The browser retries a dropped stream itself but gives up for good on an error
// status, such as the 403 while two-factor setup is still required; the header
// stays mounted across visits, so try again later instead of staying silent.
export const STREAM_RETRY_MS = 30_000;

function openUnreadStream(base: string): EventSource {
    const source = new EventSource(`${base}/notifications/stream`);
    source.addEventListener('unread', ((event: MessageEvent) => {
        try {
            const data = JSON.parse(event.data) as { count?: number };
            if (typeof data.count === 'number') {
                unreadListeners.forEach((listener) => listener(data.count!));
            }
        } catch {
            /* ignore */
        }
    }) as EventListener);
    source.addEventListener('error', () => {
        if (source.readyState !== EventSource.CLOSED) return;
        setTimeout(() => {
            if (sharedSource === source && sharedSourceUsers > 0) {
                sharedSource = openUnreadStream(sharedSourceBase);
            }
        }, STREAM_RETRY_MS);
    });
    return source;
}

export function subscribeUnreadStream(base: string, onCount: (count: number) => void) {
    if (typeof EventSource === 'undefined') return () => {};

    unreadListeners.add(onCount);
    if (!sharedSource || sharedSourceBase !== base) {
        sharedSource?.close();
        sharedSourceBase = base;
        sharedSource = openUnreadStream(base);
    }
    sharedSourceUsers += 1;

    return () => {
        unreadListeners.delete(onCount);
        sharedSourceUsers -= 1;
        if (sharedSourceUsers <= 0) {
            sharedSource?.close();
            sharedSource = null;
            sharedSourceBase = '';
            sharedSourceUsers = 0;
        }
    };
}

/** The unread count, with a panel of the latest notifications that can be marked read in place. */
export function NotificationBell() {
    const t = useT();
    const base = useBase();
    const formatDateTime = useFormatDateTime();
    const initial = usePage<SharedProps>().props.unread_notifications ?? 0;
    const [unread, setUnread] = useState(initial);
    const [open, setOpen] = useState(false);
    const [items, setItems] = useState<NotificationItem[] | null>(null);
    const [position, setPosition] = useState<CSSProperties>({});
    const button = useRef<HTMLButtonElement>(null);
    const panel = useRef<HTMLDivElement>(null);

    useEffect(() => {
        setUnread(initial);
    }, [initial]);

    useEffect(() => subscribeUnreadStream(base, setUnread), [base]);

    useEffect(() => {
        if (!open) return;
        const onDown = (event: MouseEvent) => {
            const target = event.target as Node;
            if (!panel.current?.contains(target) && !button.current?.contains(target)) setOpen(false);
        };
        const onKey = (event: KeyboardEvent) => event.key === 'Escape' && setOpen(false);
        document.addEventListener('mousedown', onDown);
        document.addEventListener('keydown', onKey);
        return () => {
            document.removeEventListener('mousedown', onDown);
            document.removeEventListener('keydown', onKey);
        };
    }, [open]);

    async function toggle() {
        if (open) return setOpen(false);
        // The bell sits in the top header toolbar.
        const rect = button.current!.getBoundingClientRect();
        const left = Math.min(Math.max(8, rect.right - PANEL_WIDTH), window.innerWidth - PANEL_WIDTH - 8);
        setPosition(
            rect.top > window.innerHeight / 2
                ? { left, bottom: window.innerHeight - rect.top + 8 }
                : { left, top: rect.bottom + 8 },
        );
        setOpen(true);
        try {
            const body = await requestJSON<{ data: NotificationItem[] }>(`${base}/notifications`);
            setItems(body?.data.slice(0, PREVIEW) ?? []);
        } catch {
            setItems([]);
            toast.error(t('Could not load notifications.'));
        }
    }

    async function markRead(item: NotificationItem) {
        if (item.read_at) return;
        await requestJSON(`${base}/notifications/${item.id}/read`, {
            method: 'POST',
        });
        setItems(
            (list) => list?.map((n) => (n.id === item.id ? { ...n, read_at: new Date().toISOString() } : n)) ?? null,
        );
        setUnread((count) => Math.max(0, count - 1));
    }

    async function openItem(item: NotificationItem) {
        try {
            await markRead(item);
        } catch {
            toast.error(t('Could not update notifications.'));
            return;
        }
        const href = notificationHref({
            type: item.type ?? '',
            title: item.title,
            href: item.href,
        });
        if (!href) return;
        setOpen(false);
        router.visit(`${base}${href}`);
    }

    async function markAll() {
        await requestJSON(`${base}/notifications/read-all`, { method: 'POST' });
        setItems(
            (list) =>
                list?.map((n) => ({
                    ...n,
                    read_at: n.read_at ?? new Date().toISOString(),
                })) ?? null,
        );
        setUnread(0);
    }

    return (
        <>
            <Button
                ref={button}
                variant="ghost"
                size="icon"
                className="relative h-8 w-8"
                aria-label={t('Notifications')}
                aria-expanded={open}
                onClick={toggle}
            >
                <Bell className="h-4 w-4" />
                {unread > 0 ? (
                    <span className="absolute -top-0.5 -right-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-red-600 px-1 text-[10px] font-medium text-white">
                        {unread > 99 ? '99+' : unread}
                    </span>
                ) : null}
            </Button>
            {open &&
                createPortal(
                    <div
                        ref={panel}
                        role="dialog"
                        aria-label={t('Notifications')}
                        style={{ ...position, width: PANEL_WIDTH }}
                        className="fixed z-50 max-w-[calc(100vw-1rem)] rounded-xl border border-zinc-200 bg-white shadow-xl dark:border-zinc-800 dark:bg-zinc-900"
                    >
                        <div className="flex items-center justify-between border-b border-zinc-100 px-4 py-2 dark:border-zinc-800">
                            <span className="text-sm font-medium">{t('Notifications')}</span>
                            {unread > 0 ? (
                                <button
                                    type="button"
                                    className="text-xs text-zinc-500 hover:text-zinc-900 dark:text-zinc-400 dark:hover:text-zinc-50"
                                    onClick={() =>
                                        void markAll().catch(() => toast.error(t('Could not update notifications.')))
                                    }
                                >
                                    {t('Mark all read')}
                                </button>
                            ) : null}
                        </div>
                        <ul className="max-h-80 overflow-y-auto">
                            {items === null ? (
                                <li className="px-4 py-6 text-center text-sm text-zinc-500 dark:text-zinc-400">
                                    {t('Loading...')}
                                </li>
                            ) : items.length === 0 ? (
                                <li className="px-4 py-6 text-center text-sm text-zinc-500 dark:text-zinc-400">
                                    {t('No notifications yet.')}
                                </li>
                            ) : (
                                items.map((item) => (
                                    <li key={item.id}>
                                        <button
                                            type="button"
                                            className={cn(
                                                'flex w-full gap-2 px-4 py-3 text-left hover:bg-zinc-50 dark:hover:bg-zinc-800',
                                                !item.read_at && 'bg-sky-50/50 dark:bg-sky-950/30',
                                            )}
                                            onClick={() => void openItem(item)}
                                        >
                                            <span
                                                aria-hidden
                                                className={cn(
                                                    'mt-1.5 h-2 w-2 shrink-0 rounded-full',
                                                    item.read_at ? 'bg-transparent' : 'bg-sky-500',
                                                )}
                                            />
                                            <span className="min-w-0 flex-1">
                                                <span className="block truncate text-sm font-medium">
                                                    {t(item.title)}
                                                </span>
                                                <span className="line-clamp-2 text-xs text-zinc-600 dark:text-zinc-400">
                                                    {t(item.body)}
                                                </span>
                                                <span className="mt-1 block text-[11px] text-zinc-400 dark:text-zinc-500">
                                                    {formatDateTime(item.created_at)}
                                                    {notificationHref({
                                                        type: item.type ?? '',
                                                        title: item.title,
                                                        href: item.href,
                                                    })
                                                        ? ` · ${t('View details')}`
                                                        : ''}
                                                </span>
                                            </span>
                                        </button>
                                    </li>
                                ))
                            )}
                        </ul>
                        <div className="border-t border-zinc-100 px-4 py-2 text-center dark:border-zinc-800">
                            <Link
                                href={`${base}/notifications`}
                                className="text-xs text-zinc-600 hover:text-zinc-900 dark:text-zinc-400 dark:hover:text-zinc-50"
                                onClick={() => setOpen(false)}
                            >
                                {t('View all notifications')}
                            </Link>
                        </div>
                    </div>,
                    document.body,
                )}
        </>
    );
}
