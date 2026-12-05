import { Link, router } from '@inertiajs/react';
import { ChevronsUpDown, X } from 'lucide-react';
import { useEffect } from 'react';

import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import {
    closeAllConsoleTabs,
    closeConsoleTab,
    closeOtherConsoleTabs,
    getConsoleTabs,
    tabTitleFor,
    touchConsoleTab,
    useConsoleTabs,
} from '@/lib/console-tabs';
import { useLocale, useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';
import type { MenuItem } from '@/types';

type Props = {
    consoleKey: string;
    path: string;
    menus: MenuItem[];
    homeHref: string;
    homeTitle: string;
};

export function ConsoleTabs({ consoleKey, path, menus, homeHref, homeTitle }: Props) {
    const t = useT();
    const locale = useLocale();
    const tabs = useConsoleTabs(consoleKey);

    useEffect(() => {
        for (const tab of getConsoleTabs(consoleKey)) {
            const title = tab.href === homeHref ? homeTitle : tabTitleFor(tab.href, menus, t);
            touchConsoleTab(consoleKey, tab.href, title);
        }
        const title = path === homeHref ? homeTitle : tabTitleFor(path, menus, t);
        touchConsoleTab(consoleKey, path === homeHref ? homeHref : path, title);
        // menus identity changes every Inertia render; locale/path are the real triggers.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [consoleKey, homeHref, homeTitle, locale, path]);

    const visible = tabs.length > 0 ? tabs : [{ href: homeHref, title: homeTitle }];

    function activate(href: string) {
        if (href === path) return;
        router.visit(href);
    }

    function close(href: string) {
        const next = closeConsoleTab(consoleKey, href);
        if (href !== path) return;
        const fallback = next[next.length - 1];
        router.visit(fallback?.href ?? homeHref);
    }

    return (
        <div className="flex h-10 shrink-0 items-center gap-1 border-b border-zinc-200 bg-white px-3">
            <div className="flex min-w-0 flex-1 items-end gap-1 overflow-x-auto">
                {visible.map((tab) => {
                    const active = tab.href === path;
                    return (
                        <div
                            key={tab.href}
                            className={cn(
                                'group relative flex max-w-[11rem] shrink-0 items-center border-b-2 text-xs transition-colors',
                                active
                                    ? 'border-zinc-900 text-zinc-900'
                                    : 'border-transparent text-zinc-500 hover:text-zinc-800',
                            )}
                        >
                            <Link
                                href={tab.href}
                                onClick={(event) => {
                                    if (tab.href === path) event.preventDefault();
                                }}
                                className="truncate px-2.5 py-2"
                                aria-current={active ? 'page' : undefined}
                            >
                                {tab.title}
                            </Link>
                            {visible.length > 1 ? (
                                <button
                                    type="button"
                                    className={cn(
                                        'mr-1 rounded-sm p-0.5 text-zinc-400 hover:bg-zinc-100 hover:text-zinc-700',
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
                })}
            </div>
            {visible.length > 1 ? (
                <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                        <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            className="h-7 w-7 shrink-0"
                            aria-label={t('Tabs')}
                        >
                            <ChevronsUpDown className="h-3.5 w-3.5" />
                        </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end">
                        <DropdownMenuItem
                            onSelect={() => {
                                const title = path === homeHref ? homeTitle : tabTitleFor(path, menus, t);
                                touchConsoleTab(consoleKey, path, title);
                                closeOtherConsoleTabs(consoleKey, path);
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
        </div>
    );
}
