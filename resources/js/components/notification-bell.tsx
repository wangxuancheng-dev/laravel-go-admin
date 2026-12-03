import { Link, usePage } from '@inertiajs/react';
import { Bell } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';
import type { SharedProps } from '@/types';

export function NotificationBell() {
    const t = useT();
    const base = useBase();
    const unread = usePage<SharedProps>().props.unread_notifications ?? 0;

    return (
        <Button asChild variant="ghost" size="sm" className="relative">
            <Link href={`${base}/notifications`} aria-label={t('Notifications')}>
                <Bell className="h-4 w-4" />
                {unread > 0 ? (
                    <span className="absolute -top-0.5 -right-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-red-600 px-1 text-[10px] font-medium text-white">
                        {unread > 99 ? '99+' : unread}
                    </span>
                ) : null}
            </Link>
        </Button>
    );
}
