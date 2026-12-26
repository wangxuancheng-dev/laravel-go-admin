import { router, usePage } from '@inertiajs/react';
import { Command } from 'cmdk';
import { Clock, Languages, Monitor, Moon, RefreshCw, Search, Sun } from 'lucide-react';
import { useEffect, useState } from 'react';

import { OPEN_KEYBOARD_SHORTCUTS } from '@/components/keyboard-shortcuts';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { sameTab, tabTitleFor, useConsoleTabs } from '@/lib/console-tabs';
import { getLocale, localeOptions, useT } from '@/lib/i18n';
import { usePreferences } from '@/lib/preferences';
import { getTheme, useTheme } from '@/lib/theme';
import { getTimezone, timezoneLabel, timezoneOptions, type Timezone } from '@/lib/timezone';
import type { SharedProps } from '@/types';

export const OPEN_COMMAND_PALETTE = 'open-command-palette';

/** Ctrl/Cmd+K jump-to-page palette over the current console's menu. */
function nextTimezone(timezone: Timezone): Timezone {
    const index = timezoneOptions.findIndex((option) => option.id === timezone);
    return timezoneOptions[(index + 1) % timezoneOptions.length].id;
}

export function CommandPalette() {
    const t = useT();
    const { chooseTheme, chooseTimezone, switchLocale } = usePreferences();
    const { props, url } = usePage<SharedProps>();
    const theme = useTheme();
    const tabs = useConsoleTabs(props.console);
    const [open, setOpen] = useState(false);
    const recent = tabs
        .filter((tab) => !sameTab(tab.href, url))
        .slice(-8)
        .reverse()
        .map((tab) => ({ ...tab, title: tabTitleFor(tab.href, props.menus ?? [], t, t(tab.title)) }));

    useEffect(() => {
        function onKeyDown(event: KeyboardEvent) {
            if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
                event.preventDefault();
                setOpen((value) => !value);
            }
        }
        function onOpen() {
            setOpen(true);
        }
        window.addEventListener('keydown', onKeyDown);
        window.addEventListener(OPEN_COMMAND_PALETTE, onOpen);
        return () => {
            window.removeEventListener('keydown', onKeyDown);
            window.removeEventListener(OPEN_COMMAND_PALETTE, onOpen);
        };
    }, []);

    function run(action: () => void) {
        setOpen(false);
        action();
    }

    const ThemeIcon = theme === 'dark' ? Moon : theme === 'light' ? Sun : Monitor;

    return (
        <Dialog open={open} onOpenChange={setOpen}>
            <DialogContent className="overflow-hidden p-0 sm:max-w-lg" aria-describedby={undefined}>
                <DialogTitle className="sr-only">{t('Search')}</DialogTitle>
                <Command
                    className="flex max-h-[min(24rem,70vh)] flex-col"
                    label={t('Search')}
                    filter={(value, search) => (value.toLowerCase().includes(search.toLowerCase()) ? 1 : 0)}
                >
                    <div className="flex items-center gap-2 border-b border-zinc-200 px-3 dark:border-zinc-800">
                        <Search className="h-4 w-4 shrink-0 text-zinc-400 dark:text-zinc-500" aria-hidden />
                        <Command.Input
                            placeholder={t('Search pages…')}
                            className="h-11 w-full bg-transparent text-sm outline-none placeholder:text-zinc-400 dark:placeholder:text-zinc-500"
                        />
                    </div>
                    <Command.List className="overflow-y-auto p-2">
                        <Command.Empty className="px-2 py-6 text-center text-sm text-zinc-500 dark:text-zinc-400">
                            {t('No pages found.')}
                        </Command.Empty>

                        <Command.Group
                            heading={t('Actions')}
                            className="[&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:py-1.5 [&_[cmdk-group-heading]]:text-xs [&_[cmdk-group-heading]]:font-medium [&_[cmdk-group-heading]]:text-zinc-500 dark:[&_[cmdk-group-heading]]:text-zinc-400"
                        >
                            <Command.Item
                                value={`${t('Refresh page')} reload`}
                                className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-2 text-sm aria-selected:bg-zinc-100 dark:aria-selected:bg-zinc-800"
                                onSelect={() => run(() => router.reload())}
                            >
                                <RefreshCw className="h-4 w-4 shrink-0 text-zinc-400 dark:text-zinc-500" />
                                {t('Refresh page')}
                            </Command.Item>
                            <Command.Item
                                value={`${t('Theme')} ${t('Light')} ${t('Dark')} ${t('System')}`}
                                className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-2 text-sm aria-selected:bg-zinc-100 dark:aria-selected:bg-zinc-800"
                                onSelect={() =>
                                    run(() => {
                                        const order = ['light', 'dark', 'system'] as const;
                                        const next = order[(order.indexOf(getTheme()) + 1) % order.length]!;
                                        chooseTheme(next);
                                    })
                                }
                            >
                                <ThemeIcon className="h-4 w-4 shrink-0 text-zinc-400 dark:text-zinc-500" />
                                {t('Cycle theme')}
                                <span className="ml-auto text-xs text-zinc-400 dark:text-zinc-500">
                                    {t(theme === 'light' ? 'Light' : theme === 'dark' ? 'Dark' : 'System')}
                                </span>
                            </Command.Item>
                            <Command.Item
                                value={`${t('Language')} ${localeOptions.map((option) => option.label).join(' ')} locale`}
                                className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-2 text-sm aria-selected:bg-zinc-100 dark:aria-selected:bg-zinc-800"
                                onSelect={() => run(() => void switchLocale(getLocale() === 'zh' ? 'en' : 'zh'))}
                            >
                                <Languages className="h-4 w-4 shrink-0 text-zinc-400 dark:text-zinc-500" />
                                {t('Toggle language')}
                                <span className="ml-auto text-xs text-zinc-400 dark:text-zinc-500">
                                    {localeOptions.find((option) => option.id === getLocale())?.label ?? getLocale()}
                                </span>
                            </Command.Item>
                            <Command.Item
                                value={`${t('Timezone')} ${timezoneOptions.map((option) => option.label).join(' ')}`}
                                className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-2 text-sm aria-selected:bg-zinc-100 dark:aria-selected:bg-zinc-800"
                                onSelect={() => run(() => chooseTimezone(nextTimezone(getTimezone())))}
                            >
                                <Clock className="h-4 w-4 shrink-0 text-zinc-400 dark:text-zinc-500" />
                                {t('Toggle timezone')}
                                <span className="ml-auto text-xs text-zinc-400 dark:text-zinc-500">
                                    {timezoneLabel(getTimezone())}
                                </span>
                            </Command.Item>
                        </Command.Group>

                        {recent.length > 0 ? (
                            <Command.Group
                                heading={t('Recent')}
                                className="[&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:py-1.5 [&_[cmdk-group-heading]]:text-xs [&_[cmdk-group-heading]]:font-medium [&_[cmdk-group-heading]]:text-zinc-500 dark:[&_[cmdk-group-heading]]:text-zinc-400"
                            >
                                {recent.map((tab) => (
                                    <Command.Item
                                        key={tab.href}
                                        value={`${tab.title} ${tab.href} recent`}
                                        className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-2 text-sm aria-selected:bg-zinc-100 dark:aria-selected:bg-zinc-800"
                                        onSelect={() => run(() => router.visit(tab.href))}
                                    >
                                        {tab.title}
                                        <span className="ml-auto text-xs text-zinc-400 dark:text-zinc-500">
                                            {tab.href}
                                        </span>
                                    </Command.Item>
                                ))}
                            </Command.Group>
                        ) : null}

                        {(() => {
                            const groups = new Map<string, typeof props.menus>();
                            for (const item of props.menus) {
                                const key = item.account
                                    ? t('Account')
                                    : item.group
                                      ? t(item.group)
                                      : item.section
                                        ? t(item.section)
                                        : t('Pages');
                                const list = groups.get(key) ?? [];
                                list.push(item);
                                groups.set(key, list);
                            }
                            return [...groups.entries()].map(([heading, items]) => (
                                <Command.Group
                                    key={heading}
                                    heading={heading}
                                    className="[&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:py-1.5 [&_[cmdk-group-heading]]:text-xs [&_[cmdk-group-heading]]:font-medium [&_[cmdk-group-heading]]:text-zinc-500 dark:[&_[cmdk-group-heading]]:text-zinc-400"
                                >
                                    {items.map((item) => (
                                        <Command.Item
                                            key={item.href}
                                            value={`${t(item.title)} ${item.href} ${heading}`}
                                            className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-2 text-sm aria-selected:bg-zinc-100 dark:aria-selected:bg-zinc-800"
                                            onSelect={() => run(() => router.visit(item.href))}
                                        >
                                            {t(item.title)}
                                            <span className="ml-auto text-xs text-zinc-400 dark:text-zinc-500">
                                                {item.href}
                                            </span>
                                        </Command.Item>
                                    ))}
                                </Command.Group>
                            ));
                        })()}
                    </Command.List>
                </Command>
                <div className="flex items-center justify-between gap-2 border-t border-zinc-100 px-3 py-2 text-xs text-zinc-400 dark:border-zinc-800 dark:text-zinc-500">
                    <span>{t('Press Ctrl+K to open')}</span>
                    <button
                        type="button"
                        className="underline-offset-2 hover:text-zinc-600 hover:underline dark:hover:text-zinc-300"
                        onClick={() => {
                            setOpen(false);
                            window.dispatchEvent(new Event(OPEN_KEYBOARD_SHORTCUTS));
                        }}
                    >
                        {t('Keyboard shortcuts')}
                    </button>
                </div>
            </DialogContent>
        </Dialog>
    );
}
