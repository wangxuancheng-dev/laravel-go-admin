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
                    <div className="flex items-center gap-2 border-b border-zinc-200 px-3">
                        <Search className="h-4 w-4 shrink-0 text-zinc-400" aria-hidden />
                        <Command.Input
                            placeholder={t('Search pages…')}
                            className="h-11 w-full bg-transparent text-sm outline-none placeholder:text-zinc-400"
                        />
                    </div>
                    <Command.List className="overflow-y-auto p-2">
                        <Command.Empty className="px-2 py-6 text-center text-sm text-zinc-500">
                            {t('No pages found.')}
                        </Command.Empty>
                        <Command.Group
                            heading={t('Pages')}
                            className="[&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:py-1.5 [&_[cmdk-group-heading]]:text-xs [&_[cmdk-group-heading]]:font-medium [&_[cmdk-group-heading]]:text-zinc-500"
                        >
                            {props.menus.map((item) => (
                                <Command.Item
                                    key={item.href}
                                    value={`${t(item.title)} ${item.href}`}
                                    className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-2 text-sm aria-selected:bg-zinc-100"
                                    onSelect={() => {
                                        setOpen(false);
                                        router.visit(item.href);
                                    }}
                                >
                                    {t(item.title)}
                                    <span className="ml-auto text-xs text-zinc-400">{item.href}</span>
                                </Command.Item>
                            ))}
                        </Command.Group>
                    </Command.List>
                </Command>
                <div className="border-t border-zinc-100 px-3 py-2 text-xs text-zinc-400">
                    {t('Press Ctrl+K to open')}
                </div>
            </DialogContent>
        </Dialog>
    );
}
