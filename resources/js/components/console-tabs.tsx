import { Link, router } from '@inertiajs/react';
import { ChevronLeft, ChevronRight, ChevronsUpDown, X } from 'lucide-react';
import { useEffect, useRef, useState, type MouseEvent } from 'react';

import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import {
    closeAllConsoleTabs,
    closeConsoleTab,
    closeConsoleTabsToLeft,
    closeConsoleTabsToRight,
    closeOtherConsoleTabs,
    getConsoleTabs,
    sameTab,
    tabPath,
    tabTitleFor,
    touchConsoleTab,
    useConsoleTabs,
    type ConsoleTab,
} from '@/lib/console-tabs';
import { useLocale, useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';
import type { MenuItem } from '@/types';

type Props = {
    consoleKey: string;
    /** Full Inertia URL including query, so list filters stick on the tab. */
    url: string;
    menus: MenuItem[];
    homeHref: string;
    homeTitle: string;
};

type TabMenuState = { href: string; x: number; y: number };

const stripScrollClass = 'scrollbar-none min-w-0 flex-1 overflow-x-auto overscroll-x-contain';

export function ConsoleTabs({ consoleKey, url, menus, homeHref, homeTitle }: Props) {
    const t = useT();
    const locale = useLocale();
    const tabs = useConsoleTabs(consoleKey);
    const [menu, setMenu] = useState<TabMenuState | null>(null);
    const [mobileOpen, setMobileOpen] = useState(false);
    const [canScrollLeft, setCanScrollLeft] = useState(false);
    const [canScrollRight, setCanScrollRight] = useState(false);
    const anchor = useRef<HTMLButtonElement>(null);
    const stripRef = useRef<HTMLDivElement>(null);
    const path = tabPath(url);

    useEffect(() => {
        for (const tab of getConsoleTabs(consoleKey)) {
            const title = tabPath(tab.href) === homeHref ? homeTitle : tabTitleFor(tab.href, menus, t, tab.title);
            touchConsoleTab(consoleKey, tab.href, title);
        }
        const existing = getConsoleTabs(consoleKey).find((tab) => sameTab(tab.href, path));
        const title = path === homeHref ? homeTitle : tabTitleFor(path, menus, t, existing?.title);
        touchConsoleTab(consoleKey, path === homeHref ? homeHref : url, title);
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [consoleKey, homeHref, homeTitle, locale, url]);

    const visible = tabs.length > 0 ? tabs : [{ href: homeHref, title: homeTitle }];
    const tabKey = visible.map((tab) => tabPath(tab.href)).join('\0');
    const current = visible.find((tab) => sameTab(tab.href, url)) ?? visible[0];
    const menuHref = menu?.href ?? url;
    const menuIndex = visible.findIndex((tab) => sameTab(tab.href, menuHref));
    const activeIndex = visible.findIndex((tab) => sameTab(tab.href, url));

    function activate(href: string) {
        if (href === url) return;
        router.visit(href);
    }

    function close(href: string) {
        const next = closeConsoleTab(consoleKey, href);
        if (!sameTab(href, url)) return;
        const fallback = next[next.length - 1];
        router.visit(fallback?.href ?? homeHref);
    }

    function updateScrollState() {
        const el = stripRef.current;
        if (!el) {
            setCanScrollLeft(false);
            setCanScrollRight(false);
            return;
        }
        const max = el.scrollWidth - el.clientWidth;
        setCanScrollLeft(el.scrollLeft > 1);
        setCanScrollRight(max > 1 && el.scrollLeft < max - 1);
    }

    function scrollStrip(direction: -1 | 1) {
        const el = stripRef.current;
        if (!el) return;
        el.scrollBy({ left: direction * Math.max(160, el.clientWidth * 0.6), behavior: 'smooth' });
    }

    useEffect(() => {
        const active = stripRef.current?.querySelector<HTMLElement>('[aria-current="page"]');
        active?.scrollIntoView({ inline: 'nearest', block: 'nearest' });
        updateScrollState();
    }, [path, tabKey]);

    useEffect(() => {
        const el = stripRef.current;
        if (!el) return;

        updateScrollState();
        const onScroll = () => updateScrollState();
        el.addEventListener('scroll', onScroll, { passive: true });

        const observer = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(updateScrollState) : null;
        observer?.observe(el);

        return () => {
            el.removeEventListener('scroll', onScroll);
            observer?.disconnect();
        };
    }, [tabKey]);

    useEffect(() => {
        function typingTarget(target: EventTarget | null) {
            if (!(target instanceof HTMLElement)) return false;
            const tag = target.tagName;
            return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target.isContentEditable;
        }

        function onKeyDown(event: KeyboardEvent) {
            if (!event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
            if (typingTarget(event.target)) return;

            if (event.key === '[' || event.key === 'ArrowLeft') {
                if (activeIndex <= 0) return;
                event.preventDefault();
                activate(visible[activeIndex - 1].href);
                return;
            }
            if (event.key === ']' || event.key === 'ArrowRight') {
                if (activeIndex < 0 || activeIndex >= visible.length - 1) return;
                event.preventDefault();
                activate(visible[activeIndex + 1].href);
                return;
            }
            if (event.key === 'w' || event.key === 'W') {
                if (visible.length <= 1) return;
                event.preventDefault();
                close(url);
            }
        }

        window.addEventListener('keydown', onKeyDown);
        return () => window.removeEventListener('keydown', onKeyDown);
        // eslint-disable-next-line react-hooks/exhaustive-deps -- tabKey is the stable identity for tab order
    }, [activeIndex, url, tabKey]);

    function refresh(href: string) {
        if (sameTab(href, url)) {
            router.reload();
            return;
        }
        router.visit(href);
    }

    function openMenu(event: MouseEvent, href: string) {
        event.preventDefault();
        setMenu({ href, x: event.clientX, y: event.clientY });
    }

    function onAuxClick(event: MouseEvent, href: string) {
        if (event.button !== 1) return;
        event.preventDefault();
        if (visible.length > 1) close(href);
    }

    function tabClass(active: boolean) {
        return cn(
            'group relative flex h-full max-w-[11rem] shrink-0 items-center border-b-2 text-xs transition-colors',
            active
                ? 'border-zinc-900 text-zinc-900 dark:border-zinc-50 dark:text-zinc-50'
                : 'border-transparent text-zinc-500 hover:text-zinc-800 dark:text-zinc-400 dark:hover:text-zinc-200',
        );
    }

    function renderTab(tab: ConsoleTab, opts?: { showClose?: boolean }) {
        const active = sameTab(tab.href, url);
        const showClose = opts?.showClose ?? visible.length > 1;
        return (
            <div
                key={tabPath(tab.href)}
                className={tabClass(active)}
                onContextMenu={(event) => openMenu(event, tab.href)}
                onAuxClick={(event) => onAuxClick(event, tab.href)}
            >
                <Link
                    href={tab.href}
                    prefetch
                    onClick={(event) => {
                        if (sameTab(tab.href, url)) event.preventDefault();
                    }}
                    className="flex h-full min-w-0 items-center px-2.5"
                    aria-current={active ? 'page' : undefined}
                >
                    <span className="truncate">{tab.title}</span>
                </Link>
                {showClose ? (
                    <button
                        type="button"
                        className={cn(
                            'mr-1 rounded-sm p-0.5 text-zinc-400 hover:bg-zinc-100 hover:text-zinc-700 dark:text-zinc-500 dark:hover:bg-zinc-800 dark:hover:text-zinc-300',
                            !active && 'opacity-0 group-hover:opacity-100 focus-visible:opacity-100',
                        )}
                        aria-label={t('Close tab')}
                        onClick={(event) => {
                            event.preventDefault();
                            event.stopPropagation();
                            close(tab.href);
                        }}
                    >
                        <X className="h-3 w-3" />
                    </button>
                ) : null}
            </div>
        );
    }

    const showScrollControls = canScrollLeft || canScrollRight;

    return (
        <div className="flex h-10 shrink-0 items-stretch gap-1 border-b border-zinc-200 bg-white px-3 dark:border-zinc-800 dark:bg-zinc-950">
            <div className="flex min-w-0 flex-1 items-center md:hidden">
                <DropdownMenu open={mobileOpen} onOpenChange={setMobileOpen}>
                    <DropdownMenuTrigger asChild>
                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            className="h-8 max-w-full justify-between gap-2 px-2 text-xs"
                        >
                            <span className="truncate">{current?.title ?? homeTitle}</span>
                            <ChevronsUpDown className="h-3.5 w-3.5 shrink-0 text-zinc-400 dark:text-zinc-500" />
                        </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="start" className="min-w-48">
                        {visible.map((tab) => (
                            <DropdownMenuItem
                                key={tabPath(tab.href)}
                                className={cn(sameTab(tab.href, url) && 'bg-zinc-100 font-medium dark:bg-zinc-800')}
                                onSelect={() => activate(tab.href)}
                            >
                                <span className="flex-1 truncate">{tab.title}</span>
                                {visible.length > 1 ? (
                                    <button
                                        type="button"
                                        className="rounded p-0.5 text-zinc-400 hover:bg-zinc-200 hover:text-zinc-700 dark:text-zinc-500 dark:hover:bg-zinc-700 dark:hover:text-zinc-300"
                                        aria-label={t('Close tab')}
                                        onClick={(event) => {
                                            event.preventDefault();
                                            event.stopPropagation();
                                            close(tab.href);
                                        }}
                                    >
                                        <X className="h-3 w-3" />
                                    </button>
                                ) : null}
                            </DropdownMenuItem>
                        ))}
                    </DropdownMenuContent>
                </DropdownMenu>
            </div>

            <div className="relative hidden min-w-0 flex-1 md:flex">
                {canScrollLeft ? (
                    <div className="pointer-events-none absolute inset-y-0 left-0 z-10 w-8 bg-gradient-to-r from-white to-transparent dark:from-zinc-950" />
                ) : null}
                {canScrollRight ? (
                    <div className="pointer-events-none absolute inset-y-0 right-0 z-10 w-8 bg-gradient-to-l from-white to-transparent dark:from-zinc-950" />
                ) : null}
                <div ref={stripRef} className={cn('flex h-full items-stretch gap-1', stripScrollClass)}>
                    {visible.map((tab) => renderTab(tab))}
                </div>
            </div>

            {showScrollControls ? (
                <div className="hidden shrink-0 items-center gap-0.5 md:flex">
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        className="h-7 w-7"
                        disabled={!canScrollLeft}
                        aria-label={t('Previous tab')}
                        onClick={() => scrollStrip(-1)}
                    >
                        <ChevronLeft className="h-3.5 w-3.5" />
                    </Button>
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        className="h-7 w-7"
                        disabled={!canScrollRight}
                        aria-label={t('Next tab')}
                        onClick={() => scrollStrip(1)}
                    >
                        <ChevronRight className="h-3.5 w-3.5" />
                    </Button>
                </div>
            ) : null}

            {visible.length > 1 ? (
                <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                        <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            className="my-auto hidden h-7 w-7 shrink-0 md:inline-flex"
                            aria-label={t('Tabs')}
                            title={t('Tab shortcuts: Alt+[ / Alt+] switch, Alt+W close')}
                        >
                            <ChevronsUpDown className="h-3.5 w-3.5" />
                        </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end">
                        <DropdownMenuItem
                            onSelect={() => {
                                const title =
                                    path === homeHref ? homeTitle : tabTitleFor(path, menus, t, current?.title);
                                touchConsoleTab(consoleKey, url, title);
                                closeOtherConsoleTabs(consoleKey, url);
                            }}
                        >
                            {t('Close others')}
                        </DropdownMenuItem>
                        <DropdownMenuItem
                            onSelect={() => {
                                closeAllConsoleTabs(consoleKey);
                                if (path !== homeHref) {
                                    activate(homeHref);
                                    return;
                                }
                                touchConsoleTab(consoleKey, homeHref, homeTitle);
                            }}
                        >
                            {t('Close all')}
                        </DropdownMenuItem>
                    </DropdownMenuContent>
                </DropdownMenu>
            ) : null}

            <DropdownMenu open={Boolean(menu)} onOpenChange={(open) => !open && setMenu(null)}>
                <DropdownMenuTrigger asChild>
                    <button
                        ref={anchor}
                        type="button"
                        aria-hidden="true"
                        tabIndex={-1}
                        className="pointer-events-none fixed h-0 w-0 opacity-0"
                        style={menu ? { left: menu.x, top: menu.y } : undefined}
                    />
                </DropdownMenuTrigger>
                <DropdownMenuContent align="start" className="min-w-44">
                    <DropdownMenuItem onSelect={() => refresh(menuHref)}>{t('Refresh')}</DropdownMenuItem>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem disabled={visible.length <= 1} onSelect={() => close(menuHref)}>
                        {t('Close tab')}
                    </DropdownMenuItem>
                    <DropdownMenuItem
                        disabled={menuIndex <= 0}
                        onSelect={() => {
                            closeConsoleTabsToLeft(consoleKey, menuHref);
                            if (!sameTab(menuHref, url) && menuIndex > 0) {
                                const left = visible.slice(0, menuIndex).some((tab) => sameTab(tab.href, url));
                                if (left) activate(menuHref);
                            }
                        }}
                    >
                        {t('Close left')}
                    </DropdownMenuItem>
                    <DropdownMenuItem
                        disabled={menuIndex < 0 || menuIndex >= visible.length - 1}
                        onSelect={() => {
                            closeConsoleTabsToRight(consoleKey, menuHref);
                            if (!sameTab(menuHref, url) && menuIndex >= 0) {
                                const right = visible.slice(menuIndex + 1).some((tab) => sameTab(tab.href, url));
                                if (right) activate(menuHref);
                            }
                        }}
                    >
                        {t('Close right')}
                    </DropdownMenuItem>
                    <DropdownMenuItem
                        disabled={visible.length <= 1}
                        onSelect={() => {
                            const target = visible.find((tab) => sameTab(tab.href, menuHref));
                            const title =
                                tabPath(menuHref) === homeHref
                                    ? homeTitle
                                    : tabTitleFor(menuHref, menus, t, target?.title);
                            touchConsoleTab(consoleKey, menuHref, title);
                            closeOtherConsoleTabs(consoleKey, menuHref);
                            if (!sameTab(menuHref, url)) activate(menuHref);
                        }}
                    >
                        {t('Close others')}
                    </DropdownMenuItem>
                    <DropdownMenuItem
                        onSelect={() => {
                            closeAllConsoleTabs(consoleKey);
                            if (path !== homeHref) {
                                activate(homeHref);
                                return;
                            }
                            touchConsoleTab(consoleKey, homeHref, homeTitle);
                        }}
                    >
                        {t('Close all')}
                    </DropdownMenuItem>
                </DropdownMenuContent>
            </DropdownMenu>
        </div>
    );
}
