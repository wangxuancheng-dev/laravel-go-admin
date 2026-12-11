import { Link, usePage } from '@inertiajs/react';
import {
    Activity,
    Bell,
    BookMarked,
    Building2,
    Cable,
    ChartColumn,
    ChevronRight,
    Clock,
    CreditCard,
    DatabaseBackup,
    Download,
    FileText,
    Globe,
    Image,
    KeyRound,
    Layers,
    Package,
    LayoutDashboard,
    ListTodo,
    Megaphone,
    Network,
    Receipt,
    ScrollText,
    Settings,
    Shield,
    ShieldAlert,
    ShieldCheck,
    Terminal,
    TriangleAlert,
    Upload,
    UserRound,
    Users,
    Wallet,
    Webhook,
    type LucideIcon,
} from 'lucide-react';
import { useEffect, useRef, useState } from 'react';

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
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';
import { menuActive } from '@/lib/console-tabs';
import { useT } from '@/lib/i18n';
import { setSidebarGroupOpen, sidebarGroupOpen } from '@/lib/sidebar-groups';
import { cn } from '@/lib/utils';
import type { MenuItem, SharedProps } from '@/types';

const icons: Record<string, LucideIcon> = {
    Activity,
    Bell,
    BookMarked,
    Building2,
    Cable,
    ChartColumn,
    Clock,
    CreditCard,
    DatabaseBackup,
    Download,
    FileText,
    Globe,
    Image,
    KeyRound,
    Layers,
    Package,
    LayoutDashboard,
    ListTodo,
    Megaphone,
    Network,
    Receipt,
    ScrollText,
    Settings,
    Shield,
    ShieldAlert,
    ShieldCheck,
    Terminal,
    TriangleAlert,
    Upload,
    UserRound,
    Users,
    Wallet,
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
            prefetch
            onClick={onNavigate}
            aria-current={active ? 'page' : undefined}
            title={collapsed ? label : undefined}
            className={cn(
                'flex h-8 items-center rounded-md text-sm transition-colors',
                collapsed ? 'justify-center px-2' : 'gap-2 px-2',
                nested && !collapsed && 'font-normal',
                active
                    ? 'bg-zinc-900/5 font-medium text-zinc-900 dark:bg-white/5 dark:text-zinc-50'
                    : 'text-zinc-600 hover:bg-zinc-900/5 hover:text-zinc-900 dark:text-zinc-400 dark:hover:bg-white/5 dark:hover:text-zinc-50',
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
    const [open, setOpen] = useState(() => sidebarGroupOpen(props.console, title, active));
    const Icon = groupIcons[title];
    const label = t(title);

    useEffect(() => {
        if (!active) return;
        setOpen(true);
        setSidebarGroupOpen(props.console, title, true);
    }, [active, props.console, title]);

    function onOpenChange(next: boolean) {
        setOpen(next);
        setSidebarGroupOpen(props.console, title, next);
    }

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
                            active
                                ? 'bg-zinc-900/5 text-zinc-900 dark:bg-white/5 dark:text-zinc-50'
                                : 'text-zinc-600 dark:text-zinc-400',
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
                            <Link href={item.href} prefetch onClick={onNavigate}>
                                {t(item.title)}
                            </Link>
                        </DropdownMenuItem>
                    ))}
                </DropdownMenuContent>
            </DropdownMenu>
        );
    }

    return (
        <Collapsible open={open} onOpenChange={onOpenChange}>
            <CollapsibleTrigger
                className={cn(
                    'flex h-8 w-full items-center gap-2 rounded-md px-2 text-sm transition-colors',
                    active
                        ? 'text-zinc-900 dark:text-zinc-50'
                        : 'text-zinc-600 hover:bg-zinc-900/5 hover:text-zinc-900 dark:text-zinc-400 dark:hover:bg-white/5 dark:hover:text-zinc-50',
                )}
            >
                {Icon ? <Icon aria-hidden="true" className="h-4 w-4 shrink-0" /> : null}
                <span className="flex-1 truncate text-left">{label}</span>
                <ChevronRight
                    aria-hidden="true"
                    className={cn(
                        'h-4 w-4 shrink-0 text-zinc-400 transition-transform duration-200 dark:text-zinc-500',
                        open && 'rotate-90',
                    )}
                />
            </CollapsibleTrigger>
            <CollapsibleContent className="mx-3.5 mt-0.5 flex flex-col gap-0.5 border-l border-zinc-200 px-2.5 py-0.5 dark:border-zinc-800">
                {items.map((item) => (
                    <NavLink key={item.href} item={item} onNavigate={onNavigate} nested />
                ))}
            </CollapsibleContent>
        </Collapsible>
    );
}

export function NavLinks({ onNavigate, collapsed }: { onNavigate?: () => void; collapsed?: boolean }) {
    const { props, url } = usePage<SharedProps>();
    const t = useT();
    const sections = buildNav(props.menus);
    const navRef = useRef<HTMLElement>(null);

    useEffect(() => {
        const active = navRef.current?.querySelector<HTMLElement>('[aria-current="page"]');
        active?.scrollIntoView({ block: 'nearest' });
    }, [url, collapsed]);

    return (
        <nav
            ref={navRef}
            className="scrollbar-thin flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto overscroll-y-contain px-2 py-2"
        >
            {sections.map((section, index) => (
                <div key={`${section.title}-${index}`} className="flex flex-col gap-0.5">
                    {section.title && !collapsed ? (
                        <div className="px-2 pb-1 text-xs font-medium text-zinc-500 dark:text-zinc-400">
                            {t(section.title)}
                        </div>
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
