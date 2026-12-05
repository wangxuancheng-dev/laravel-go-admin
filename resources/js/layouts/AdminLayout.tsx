import { Link, router, usePage } from '@inertiajs/react';
import {
    Activity,
    Bell,
    BookMarked,
    Building2,
    Cable,
    ChartColumn,
    ChevronDown,
    CreditCard,
    Download,
    FileText,
    Image,
    KeyRound,
    Layers,
    LayoutDashboard,
    ListTodo,
    LogOut,
    Menu,
    ScrollText,
    Search,
    Settings,
    Shield,
    ShieldAlert,
    ShieldCheck,
    TriangleAlert,
    Upload,
    UserRound,
    Users,
    Webhook,
    type LucideIcon,
} from 'lucide-react';
import { useEffect, useState, type PropsWithChildren } from 'react';

import { CommandPalette, OPEN_COMMAND_PALETTE } from '@/components/command-palette';
import { ConfirmProvider } from '@/components/confirm-dialog';
import { LocaleSwitcher } from '@/components/locale-switcher';
import { NotificationBell } from '@/components/notification-bell';
import { ShellWidthSwitcher } from '@/components/shell-width-switcher';
import { TimezoneSwitcher } from '@/components/timezone-switcher';
import { Toaster } from '@/components/toaster';
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar';
import { Button } from '@/components/ui/button';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import { Sheet, SheetContent, SheetTitle, SheetTrigger } from '@/components/ui/sheet';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';
import { useT } from '@/lib/i18n';
import { useShellWidth } from '@/lib/shell-width';
import { cn, useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import type { MenuItem, SharedProps } from '@/types';

const icons: Record<string, LucideIcon> = {
    Activity,
    Bell,
    BookMarked,
    Building2,
    Cable,
    ChartColumn,
    CreditCard,
    Download,
    FileText,
    Image,
    KeyRound,
    Layers,
    LayoutDashboard,
    ListTodo,
    ScrollText,
    Settings,
    Shield,
    ShieldAlert,
    ShieldCheck,
    TriangleAlert,
    Upload,
    UserRound,
    Users,
    Webhook,
};

const groupIcons: Record<string, LucideIcon> = {
    API: Cable,
    System: ShieldAlert,
};

type NavEntry = { kind: 'link'; item: MenuItem } | { kind: 'group'; title: string; items: MenuItem[] };
type NavSection = { title: string; entries: NavEntry[] };

function buildNav(menus: MenuItem[]): NavSection[] {
    const sections: NavSection[] = [];
    let current: NavSection | null = null;

    const ensure = (title: string) => {
        if (!current || current.title !== title) {
            current = { title, entries: [] };
            sections.push(current);
        }
        return current;
    };

    for (let i = 0; i < menus.length;) {
        const item = menus[i];
        if (item.account) {
            i += 1;
            continue;
        }
        const section = ensure(item.section ?? '');
        if (item.group) {
            const title = item.group;
            const items: MenuItem[] = [];
            while (i < menus.length && !menus[i].account && menus[i].group === title) {
                items.push(menus[i]);
                i += 1;
            }
            if (items.length === 1) {
                section.entries.push({ kind: 'link', item: items[0] });
            } else {
                section.entries.push({ kind: 'group', title, items });
            }
            continue;
        }
        section.entries.push({ kind: 'link', item });
        i += 1;
    }

    return sections;
}

function pathActive(path: string, href: string) {
    return path === href || path.startsWith(`${href}/`);
}

function NavLink({ item, onNavigate, nested }: { item: MenuItem; onNavigate?: () => void; nested?: boolean }) {
    const { url } = usePage<SharedProps>();
    const t = useT();
    const path = url.split('?')[0];
    const active = pathActive(path, item.href);
    const Icon = icons[item.icon];

    return (
        <Link
            href={item.href}
            onClick={onNavigate}
            aria-current={active ? 'page' : undefined}
            className={cn(
                'flex items-center gap-2 rounded-lg text-sm transition-colors',
                nested ? 'px-3 py-1.5' : 'px-3 py-2',
                active ? 'bg-zinc-900 text-white' : 'text-zinc-600 hover:bg-zinc-100',
            )}
        >
            {Icon ? <Icon aria-hidden="true" className="h-4 w-4 shrink-0" /> : null}
            {t(item.title)}
        </Link>
    );
}

function NavGroup({ title, items, onNavigate }: { title: string; items: MenuItem[]; onNavigate?: () => void }) {
    const { url } = usePage<SharedProps>();
    const t = useT();
    const path = url.split('?')[0];
    const active = items.some((item) => pathActive(path, item.href));
    const [open, setOpen] = useState(active);
    const Icon = groupIcons[title];

    useEffect(() => {
        if (active) setOpen(true);
    }, [active]);

    return (
        <Collapsible open={open} onOpenChange={setOpen}>
            <CollapsibleTrigger
                className={cn(
                    'flex w-full items-center gap-2 rounded-lg px-3 py-2 text-sm transition-colors',
                    active ? 'text-zinc-900' : 'text-zinc-600 hover:bg-zinc-100',
                )}
            >
                {Icon ? <Icon aria-hidden="true" className="h-4 w-4 shrink-0" /> : null}
                <span className="flex-1 text-left">{t(title)}</span>
                <ChevronDown
                    aria-hidden="true"
                    className={cn('h-4 w-4 shrink-0 text-zinc-400 transition-transform', open && 'rotate-180')}
                />
            </CollapsibleTrigger>
            <CollapsibleContent className="mt-0.5 ml-3 flex flex-col gap-0.5 border-l border-zinc-100 pl-2">
                {items.map((item) => (
                    <NavLink key={item.href} item={item} onNavigate={onNavigate} nested />
                ))}
            </CollapsibleContent>
        </Collapsible>
    );
}

function NavLinks({ onNavigate }: { onNavigate?: () => void }) {
    const { props } = usePage<SharedProps>();
    const t = useT();
    const sections = buildNav(props.menus);

    return (
        <nav className="flex flex-1 flex-col gap-1 overflow-y-auto">
            {sections.map((section, index) => (
                <div key={`${section.title}-${index}`} className={cn('flex flex-col gap-1', index > 0 && 'mt-3')}>
                    {section.title ? (
                        <div className="px-3 pb-1 text-[10px] font-medium tracking-[0.16em] text-zinc-400 uppercase">
                            {t(section.title)}
                        </div>
                    ) : null}
                    {section.entries.map((entry) =>
                        entry.kind === 'link' ? (
                            <NavLink key={entry.item.href} item={entry.item} onNavigate={onNavigate} />
                        ) : (
                            <NavGroup
                                key={entry.title}
                                title={entry.title}
                                items={entry.items}
                                onNavigate={onNavigate}
                            />
                        ),
                    )}
                </div>
            ))}
        </nav>
    );
}

function initials(name?: string | null) {
    if (!name) return '?';
    return name
        .split(/\s+/)
        .slice(0, 2)
        .map((part) => part[0]?.toUpperCase() ?? '')
        .join('');
}

function Account() {
    const { props } = usePage<SharedProps>();
    const t = useT();
    const base = useBase();
    const { busy, run } = useVisitLock();
    const profile = props.menus.find((item) => item.account && item.href.endsWith('/profile'));

    return (
        <div className="mt-4 border-t border-zinc-100 pt-4">
            <div className="flex items-center gap-2 px-2">
                <Avatar className="ring-1 ring-zinc-200">
                    {props.auth.user?.avatar_url ? <AvatarImage src={props.auth.user.avatar_url} alt="" /> : null}
                    <AvatarFallback>{initials(props.auth.user?.name)}</AvatarFallback>
                </Avatar>
                <div className="min-w-0">
                    <div className="truncate text-sm font-medium">{props.auth.user?.name}</div>
                    <div className="truncate text-xs text-zinc-500">{props.auth.user?.email}</div>
                </div>
            </div>
            <div className="mt-2 flex flex-wrap items-center justify-between gap-1">
                <div className="flex items-center gap-0.5">
                    {profile ? (
                        <Button variant="ghost" size="sm" asChild>
                            <Link href={profile.href}>
                                <UserRound className="h-4 w-4" />
                                {t('Profile')}
                            </Link>
                        </Button>
                    ) : (
                        <Button variant="ghost" size="sm" asChild>
                            <Link href={`${base}/profile`}>
                                <UserRound className="h-4 w-4" />
                                {t('Profile')}
                            </Link>
                        </Button>
                    )}
                    <Button
                        variant="ghost"
                        size="sm"
                        disabled={busy}
                        onClick={() => run((opts) => router.post('/logout', {}, opts))}
                    >
                        <LogOut className="h-4 w-4" />
                        {t('Log out')}
                    </Button>
                </div>
                <div className="flex flex-wrap items-center">
                    <Tooltip>
                        <TooltipTrigger asChild>
                            <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                aria-label={t('Search pages…')}
                                onClick={() => window.dispatchEvent(new Event(OPEN_COMMAND_PALETTE))}
                            >
                                <Search className="h-4 w-4" />
                            </Button>
                        </TooltipTrigger>
                        <TooltipContent>{t('Press Ctrl+K to open')}</TooltipContent>
                    </Tooltip>
                    <NotificationBell />
                    <ShellWidthSwitcher />
                    <TimezoneSwitcher />
                    <LocaleSwitcher />
                </div>
            </div>
        </div>
    );
}

/**
 * Shell for both consoles, kept mounted across visits (see app.tsx); the
 * server sends only the menu items the user may open.
 */
export default function AdminLayout({ children }: PropsWithChildren) {
    const { props, url } = usePage<SharedProps>();
    const t = useT();
    const shellWidth = useShellWidth();
    const shellMax = shellWidth === 'full' ? 'max-w-none' : 'max-w-7xl';
    const [menuOpen, setMenuOpen] = useState(false);
    const { busy: leaving, run: leaveRun } = useVisitLock();
    useEffect(() => router.on('navigate', () => setMenuOpen(false)), []);
    const current = props.menus.find((item) => {
        const path = url.split('?')[0];
        return path === item.href || path.startsWith(`${item.href}/`);
    });
    const consoleName = props.console === 'platform' ? t('Platform') : t('Admin');

    const impersonating = props.impersonating;

    return (
        <TooltipProvider delayDuration={200}>
            <ConfirmProvider>
                <Toaster />
                <CommandPalette />
                <div className="min-h-screen bg-zinc-50 text-zinc-900">
                    {impersonating ? (
                        <div className="border-b border-amber-200 bg-amber-50 px-4 py-2 text-sm text-amber-950">
                            <div
                                className={cn(
                                    'mx-auto flex flex-wrap items-center justify-between gap-2 md:px-6 lg:px-8',
                                    shellMax,
                                )}
                            >
                                <p>
                                    {t('Viewing as {email}', { email: impersonating.email })}
                                    {impersonating.tenant ? (
                                        <span className="text-amber-800">
                                            {' '}
                                            ({t('tenant')} {impersonating.tenant})
                                        </span>
                                    ) : null}
                                </p>
                                <Button
                                    size="sm"
                                    variant="outline"
                                    className="border-amber-300 bg-white"
                                    disabled={leaving}
                                    onClick={() => leaveRun((opts) => router.post('/impersonation/leave', {}, opts))}
                                >
                                    {t('Exit impersonation')}
                                </Button>
                            </div>
                        </div>
                    ) : null}
                    <header className="sticky top-0 z-40 border-b border-zinc-200 bg-white md:hidden">
                        <div className="flex items-center gap-1 px-2 py-2">
                            <Sheet open={menuOpen} onOpenChange={setMenuOpen}>
                                <SheetTrigger asChild>
                                    <Button variant="ghost" size="sm" aria-label={t('Open menu')}>
                                        <Menu className="h-5 w-5" />
                                    </Button>
                                </SheetTrigger>
                                <SheetContent>
                                    <div className="mb-4 px-2">
                                        <div className="text-xs font-medium tracking-[0.2em] text-zinc-400 uppercase">
                                            {consoleName}
                                        </div>
                                        <SheetTitle className="mt-1 text-lg font-semibold">{props.name}</SheetTitle>
                                    </div>
                                    <NavLinks onNavigate={() => setMenuOpen(false)} />
                                    <Account />
                                </SheetContent>
                            </Sheet>
                            <div className="min-w-0 flex-1">
                                <div className="truncate text-[10px] font-medium tracking-[0.2em] text-zinc-400 uppercase">
                                    {props.name}
                                </div>
                                <div className="truncate font-semibold">{current ? t(current.title) : consoleName}</div>
                            </div>
                            <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                aria-label={t('Search pages…')}
                                onClick={() => window.dispatchEvent(new Event(OPEN_COMMAND_PALETTE))}
                            >
                                <Search className="h-4 w-4" />
                            </Button>
                            <NotificationBell />
                        </div>
                    </header>

                    <div
                        className={cn(
                            'mx-auto flex items-start gap-4 px-3 py-4 sm:gap-6 sm:px-4 sm:py-6 md:px-6 lg:px-8',
                            shellMax,
                        )}
                    >
                        <aside className="sticky top-6 hidden h-[calc(100vh-3rem)] w-56 shrink-0 flex-col self-start overflow-y-auto rounded-2xl border border-zinc-200 bg-white p-3 md:flex lg:w-60 lg:p-4">
                            <div className="mb-6 px-2">
                                <div className="text-xs font-medium tracking-[0.2em] text-zinc-400 uppercase">
                                    {consoleName}
                                </div>
                                <div className="mt-1 text-lg font-semibold">{props.name}</div>
                            </div>
                            <NavLinks />
                            <Account />
                        </aside>

                        <main className="flex min-w-0 flex-1 flex-col gap-4 pb-8 sm:gap-6">{children}</main>
                    </div>
                </div>
            </ConfirmProvider>
        </TooltipProvider>
    );
}
