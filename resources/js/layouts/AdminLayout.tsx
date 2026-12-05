import { Link, router, usePage } from '@inertiajs/react';
import {
    Activity,
    Bell,
    BookMarked,
    Building2,
    Cable,
    ChartColumn,
    ChevronRight,
    ChevronsUpDown,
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
    PanelLeft,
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
import { ConsoleTabs } from '@/components/console-tabs';
import { LocaleSwitcher } from '@/components/locale-switcher';
import { NotificationBell } from '@/components/notification-bell';
import { ShellWidthSwitcher } from '@/components/shell-width-switcher';
import { TimezoneSwitcher } from '@/components/timezone-switcher';
import { Toaster } from '@/components/toaster';
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar';
import { Button } from '@/components/ui/button';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuLabel,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { Separator } from '@/components/ui/separator';
import { Sheet, SheetContent, SheetTitle, SheetTrigger } from '@/components/ui/sheet';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';
import { matchMenu, menuActive } from '@/lib/console-tabs';
import { useT } from '@/lib/i18n';
import { useShellWidth } from '@/lib/shell-width';
import { setSidebarCollapsed, useSidebarCollapsed } from '@/lib/sidebar-collapsed';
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

function NavLink({
    item,
    onNavigate,
    nested,
    collapsed,
}: {
    item: MenuItem;
    onNavigate?: () => void;
    nested?: boolean;
    collapsed?: boolean;
}) {
    const { props, url } = usePage<SharedProps>();
    const t = useT();
    const path = url.split('?')[0];
    const active = menuActive(path, item.href, props.menus);
    const Icon = icons[item.icon];
    const label = t(item.title);

    const link = (
        <Link
            href={item.href}
            onClick={onNavigate}
            aria-current={active ? 'page' : undefined}
            title={collapsed ? label : undefined}
            className={cn(
                'flex h-8 items-center rounded-md text-sm transition-colors',
                collapsed ? 'justify-center px-2' : 'gap-2 px-2',
                nested && !collapsed && 'font-normal',
                active
                    ? 'bg-zinc-900/5 font-medium text-zinc-900'
                    : 'text-zinc-600 hover:bg-zinc-900/5 hover:text-zinc-900',
            )}
        >
            {Icon ? <Icon aria-hidden="true" className="h-4 w-4 shrink-0" /> : null}
            {!collapsed ? <span className="truncate">{label}</span> : null}
            {collapsed ? <span className="sr-only">{label}</span> : null}
        </Link>
    );

    if (!collapsed) return link;

    return (
        <Tooltip>
            <TooltipTrigger asChild>{link}</TooltipTrigger>
            <TooltipContent side="right" sideOffset={8}>
                {label}
            </TooltipContent>
        </Tooltip>
    );
}

function NavGroup({
    title,
    items,
    onNavigate,
    collapsed,
}: {
    title: string;
    items: MenuItem[];
    onNavigate?: () => void;
    collapsed?: boolean;
}) {
    const { props, url } = usePage<SharedProps>();
    const t = useT();
    const path = url.split('?')[0];
    const active = items.some((item) => menuActive(path, item.href, props.menus));
    const [open, setOpen] = useState(active);
    const Icon = groupIcons[title];
    const label = t(title);

    useEffect(() => {
        if (active) setOpen(true);
    }, [active]);

    if (collapsed) {
        return (
            <DropdownMenu>
                <DropdownMenuTrigger asChild>
                    <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        aria-label={label}
                        title={label}
                        className={cn(
                            'h-8 w-full justify-center px-2',
                            active ? 'bg-zinc-900/5 text-zinc-900' : 'text-zinc-600',
                        )}
                    >
                        {Icon ? <Icon aria-hidden="true" className="h-4 w-4" /> : <span>{label[0]}</span>}
                    </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent side="right" align="start" className="min-w-44">
                    <DropdownMenuLabel>{label}</DropdownMenuLabel>
                    <DropdownMenuSeparator />
                    {items.map((item) => (
                        <DropdownMenuItem key={item.href} asChild>
                            <Link href={item.href} onClick={onNavigate}>
                                {t(item.title)}
                            </Link>
                        </DropdownMenuItem>
                    ))}
                </DropdownMenuContent>
            </DropdownMenu>
        );
    }

    return (
        <Collapsible open={open} onOpenChange={setOpen}>
            <CollapsibleTrigger
                className={cn(
                    'flex h-8 w-full items-center gap-2 rounded-md px-2 text-sm transition-colors',
                    active ? 'text-zinc-900' : 'text-zinc-600 hover:bg-zinc-900/5 hover:text-zinc-900',
                )}
            >
                {Icon ? <Icon aria-hidden="true" className="h-4 w-4 shrink-0" /> : null}
                <span className="flex-1 truncate text-left">{label}</span>
                <ChevronRight
                    aria-hidden="true"
                    className={cn(
                        'h-4 w-4 shrink-0 text-zinc-400 transition-transform duration-200',
                        open && 'rotate-90',
                    )}
                />
            </CollapsibleTrigger>
            <CollapsibleContent className="mx-3.5 mt-0.5 flex flex-col gap-0.5 border-l border-zinc-200 px-2.5 py-0.5">
                {items.map((item) => (
                    <NavLink key={item.href} item={item} onNavigate={onNavigate} nested />
                ))}
            </CollapsibleContent>
        </Collapsible>
    );
}

function NavLinks({ onNavigate, collapsed }: { onNavigate?: () => void; collapsed?: boolean }) {
    const { props } = usePage<SharedProps>();
    const t = useT();
    const sections = buildNav(props.menus);

    return (
        <nav className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-2 py-2">
            {sections.map((section, index) => (
                <div key={`${section.title}-${index}`} className="flex flex-col gap-0.5">
                    {section.title && !collapsed ? (
                        <div className="px-2 pb-1 text-xs font-medium text-zinc-500">{t(section.title)}</div>
                    ) : null}
                    {section.entries.map((entry) =>
                        entry.kind === 'link' ? (
                            <NavLink
                                key={entry.item.href}
                                item={entry.item}
                                onNavigate={onNavigate}
                                collapsed={collapsed}
                            />
                        ) : (
                            <NavGroup
                                key={entry.title}
                                title={entry.title}
                                items={entry.items}
                                onNavigate={onNavigate}
                                collapsed={collapsed}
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

function NavUser({ collapsed, side = 'right' }: { collapsed?: boolean; side?: 'right' | 'top' }) {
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
                                <div className="truncate text-xs text-zinc-500">{email}</div>
                            </div>
                            <ChevronsUpDown className="h-4 w-4 shrink-0 text-zinc-400" />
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
                            <div className="truncate text-xs text-zinc-500">{email}</div>
                        </div>
                    </div>
                </DropdownMenuLabel>
                <DropdownMenuSeparator />
                <DropdownMenuItem asChild>
                    <Link href={profileHref}>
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

function HeaderTools() {
    const t = useT();

    return (
        <div className="flex items-center gap-1">
            <Tooltip>
                <TooltipTrigger asChild>
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        className="h-8 w-8"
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
    );
}

function Brand({ collapsed, consoleName, name }: { collapsed?: boolean; consoleName: string; name: string }) {
    if (collapsed) {
        return (
            <div className="flex h-14 items-center justify-center px-2">
                <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-zinc-900 text-xs font-semibold text-white">
                    {consoleName.slice(0, 1)}
                </div>
            </div>
        );
    }

    return (
        <div className="flex h-14 items-center gap-2 px-3">
            <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-zinc-900 text-xs font-semibold text-white">
                {consoleName.slice(0, 1)}
            </div>
            <div className="min-w-0 leading-tight">
                <div className="truncate text-sm font-semibold">{name}</div>
                <div className="truncate text-xs text-zinc-500">{consoleName}</div>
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
    const collapsed = useSidebarCollapsed();
    const shellMax = shellWidth === 'full' ? 'max-w-none' : 'max-w-7xl';
    const [menuOpen, setMenuOpen] = useState(false);
    const { busy: leaving, run: leaveRun } = useVisitLock();
    useEffect(() => router.on('navigate', () => setMenuOpen(false)), []);
    const path = url.split('?')[0];
    const current = matchMenu(path, props.menus);
    const consoleName = props.console === 'platform' ? t('Platform') : t('Admin');
    const homeItem = props.menus.find((item) => !item.account && item.href.endsWith('/dashboard'));
    const homeHref = homeItem?.href ?? (props.console === 'platform' ? '/platform/dashboard' : '/dashboard');
    const homeTitle = homeItem ? t(homeItem.title) : t('Dashboard');
    const impersonating = props.impersonating;

    return (
        <TooltipProvider delayDuration={200}>
            <ConfirmProvider>
                <Toaster />
                <CommandPalette />
                <div className="flex h-dvh flex-col overflow-hidden bg-white text-zinc-900">
                    {impersonating ? (
                        <div className="shrink-0 border-b border-amber-200 bg-amber-50 px-4 py-2 text-sm text-amber-950">
                            <div className="flex flex-wrap items-center justify-between gap-2">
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

                    <div className="flex min-h-0 flex-1">
                        <aside
                            className={cn(
                                'hidden h-full min-h-0 shrink-0 flex-col overflow-hidden border-r border-zinc-200 bg-zinc-50/40 transition-[width] duration-200 ease-linear md:flex',
                                collapsed ? 'w-14' : 'w-64',
                            )}
                        >
                            <Brand collapsed={collapsed} consoleName={consoleName} name={props.name} />
                            <Separator />
                            <NavLinks collapsed={collapsed} />
                            <div className="mt-auto shrink-0 border-t border-zinc-200 p-2">
                                <NavUser collapsed={collapsed} />
                            </div>
                        </aside>

                        <div className="flex min-w-0 flex-1 flex-col bg-white">
                            <header className="flex h-14 shrink-0 items-center gap-2 border-b border-zinc-200 px-3">
                                <div className="flex min-w-0 flex-1 items-center gap-2">
                                    <Sheet open={menuOpen} onOpenChange={setMenuOpen}>
                                        <SheetTrigger asChild>
                                            <Button
                                                variant="ghost"
                                                size="icon"
                                                className="h-8 w-8 md:hidden"
                                                aria-label={t('Open menu')}
                                            >
                                                <Menu className="h-4 w-4" />
                                            </Button>
                                        </SheetTrigger>
                                        <SheetContent className="w-72 p-0">
                                            <div className="shrink-0 border-b border-zinc-200">
                                                <Brand consoleName={consoleName} name={props.name} />
                                                <SheetTitle className="sr-only">{props.name}</SheetTitle>
                                            </div>
                                            <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
                                                <NavLinks onNavigate={() => setMenuOpen(false)} />
                                                <div className="mt-auto shrink-0 border-t border-zinc-200 p-2">
                                                    <NavUser side="top" />
                                                </div>
                                            </div>
                                        </SheetContent>
                                    </Sheet>

                                    <Tooltip>
                                        <TooltipTrigger asChild>
                                            <Button
                                                type="button"
                                                variant="ghost"
                                                size="icon"
                                                className="hidden h-8 w-8 md:inline-flex"
                                                aria-label={collapsed ? t('Expand menu') : t('Collapse menu')}
                                                aria-pressed={collapsed}
                                                onClick={() => setSidebarCollapsed(!collapsed)}
                                            >
                                                <PanelLeft className="h-4 w-4" />
                                            </Button>
                                        </TooltipTrigger>
                                        <TooltipContent>
                                            {collapsed ? t('Expand menu') : t('Collapse menu')}
                                        </TooltipContent>
                                    </Tooltip>

                                    <Separator orientation="vertical" className="mr-1 hidden h-4 md:block" />

                                    <div className="min-w-0">
                                        <div className="truncate text-sm font-medium">
                                            {current ? t(current.title) : consoleName}
                                        </div>
                                    </div>
                                </div>
                                <HeaderTools />
                            </header>

                            <ConsoleTabs
                                consoleKey={props.console}
                                path={path}
                                menus={props.menus}
                                homeHref={homeHref}
                                homeTitle={homeTitle}
                            />

                            <main className="min-h-0 flex-1 overflow-y-auto bg-zinc-50/50">
                                <div className={cn('mx-auto flex w-full flex-col gap-4 p-4 md:gap-6 md:p-6', shellMax)}>
                                    {children}
                                </div>
                            </main>
                        </div>
                    </div>
                </div>
            </ConfirmProvider>
        </TooltipProvider>
    );
}
