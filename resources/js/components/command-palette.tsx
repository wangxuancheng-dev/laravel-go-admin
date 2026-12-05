import { router, usePage } from '@inertiajs/react';
import { Command } from 'cmdk';
import { Search } from 'lucide-react';
import { useEffect, useState } from 'react';

import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { useT } from '@/lib/i18n';
import type { SharedProps } from '@/types';

export const OPEN_COMMAND_PALETTE = 'open-command-palette';

/** Ctrl/Cmd+K jump-to-page palette over the current console's menu. */
export function CommandPalette() {
    const t = useT();
    const { props } = usePage<SharedProps>();
    const [open, setOpen] = useState(false);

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
                                            onSelect={() => {
                                                setOpen(false);
                                                router.visit(item.href);
                                            }}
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
                <div className="border-t border-zinc-100 px-3 py-2 text-xs text-zinc-400 dark:border-zinc-800 dark:text-zinc-500">
                    {t('Press Ctrl+K to open')}
                </div>
            </DialogContent>
        </Dialog>
    );
}
