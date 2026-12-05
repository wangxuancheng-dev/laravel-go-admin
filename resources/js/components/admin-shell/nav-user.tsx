import { Link, router, usePage } from '@inertiajs/react';
import { ChevronsUpDown, LogOut, UserRound } from 'lucide-react';

import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar';
import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuLabel,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { useT } from '@/lib/i18n';
import { cn, useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import type { SharedProps } from '@/types';

function initials(name?: string | null) {
    if (!name) return '?';
    return name
        .split(/\s+/)
        .slice(0, 2)
        .map((part) => part[0]?.toUpperCase() ?? '')
        .join('');
}

export function NavUser({ collapsed, side = 'right' }: { collapsed?: boolean; side?: 'right' | 'top' }) {
    const { props } = usePage<SharedProps>();
    const t = useT();
    const base = useBase();
    const { busy, run } = useVisitLock();
    const profile = props.menus.find((item) => item.account && item.href.endsWith('/profile'));
    const profileHref = profile?.href ?? `${base}/profile`;
    const name = props.auth.user?.name ?? '';
    const email = props.auth.user?.email ?? '';

    return (
        <DropdownMenu>
            <DropdownMenuTrigger asChild>
                <Button
                    type="button"
                    variant="ghost"
                    className={cn('h-auto w-full gap-2 px-2 py-1.5', collapsed ? 'justify-center' : 'justify-start')}
                >
                    <Avatar className="h-8 w-8 rounded-lg">
                        {props.auth.user?.avatar_url ? <AvatarImage src={props.auth.user.avatar_url} alt="" /> : null}
                        <AvatarFallback className="rounded-lg">{initials(name)}</AvatarFallback>
                    </Avatar>
                    {!collapsed ? (
                        <>
                            <div className="min-w-0 flex-1 text-left text-sm leading-tight">
                                <div className="truncate font-medium">{name}</div>
                                <div className="truncate text-xs text-zinc-500 dark:text-zinc-400">{email}</div>
                            </div>
                            <ChevronsUpDown className="h-4 w-4 shrink-0 text-zinc-400 dark:text-zinc-500" />
                        </>
                    ) : (
                        <span className="sr-only">{name}</span>
                    )}
                </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent className="min-w-56" side={collapsed ? side : 'top'} align="end" sideOffset={4}>
                <DropdownMenuLabel className="p-0 font-normal">
                    <div className="flex items-center gap-2 px-1 py-1.5 text-left text-sm">
                        <Avatar className="h-8 w-8 rounded-lg">
                            {props.auth.user?.avatar_url ? (
                                <AvatarImage src={props.auth.user.avatar_url} alt="" />
                            ) : null}
                            <AvatarFallback className="rounded-lg">{initials(name)}</AvatarFallback>
                        </Avatar>
                        <div className="min-w-0 flex-1 leading-tight">
                            <div className="truncate font-medium">{name}</div>
                            <div className="truncate text-xs text-zinc-500 dark:text-zinc-400">{email}</div>
                        </div>
                    </div>
                </DropdownMenuLabel>
                <DropdownMenuSeparator />
                <DropdownMenuItem asChild>
                    <Link href={profileHref} prefetch>
                        <UserRound className="h-4 w-4" />
                        {t('Profile')}
                    </Link>
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem disabled={busy} onSelect={() => run((opts) => router.post('/logout', {}, opts))}>
                    <LogOut className="h-4 w-4" />
                    {t('Log out')}
                </DropdownMenuItem>
            </DropdownMenuContent>
        </DropdownMenu>
    );
}
