import { CircleHelp } from 'lucide-react';
import { useEffect, useState } from 'react';

import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { useT } from '@/lib/i18n';

export const OPEN_KEYBOARD_SHORTCUTS = 'open-keyboard-shortcuts';

const shortcuts = [
    { keys: 'Ctrl+K', label: 'Open command palette' },
    { keys: 'Alt+[', label: 'Previous tab' },
    { keys: 'Alt+]', label: 'Next tab' },
    { keys: 'Alt+W', label: 'Close current tab' },
    { keys: '?', label: 'Keyboard shortcuts' },
] as const;

/** Header “?” dialog listing console shortcuts. */
export function KeyboardShortcutsButton() {
    const t = useT();
    const [open, setOpen] = useState(false);

    useEffect(() => {
        function onKeyDown(event: KeyboardEvent) {
            if (event.defaultPrevented || event.metaKey || event.ctrlKey || event.altKey) return;
            const target = event.target as HTMLElement | null;
            if (target && target.closest('input, textarea, select, [contenteditable=true]')) return;
            if (event.key === '?' || (event.key === '/' && event.shiftKey)) {
                event.preventDefault();
                setOpen((value) => !value);
            }
        }
        function onOpen() {
            setOpen(true);
        }
        window.addEventListener('keydown', onKeyDown);
        window.addEventListener(OPEN_KEYBOARD_SHORTCUTS, onOpen);
        return () => {
            window.removeEventListener('keydown', onKeyDown);
            window.removeEventListener(OPEN_KEYBOARD_SHORTCUTS, onOpen);
        };
    }, []);

    return (
        <>
            <Button
                type="button"
                variant="ghost"
                size="icon"
                className="h-8 w-8"
                aria-label={t('Keyboard shortcuts')}
                title={t('Keyboard shortcuts')}
                onClick={() => setOpen(true)}
            >
                <CircleHelp className="h-4 w-4" />
            </Button>
            <Dialog open={open} onOpenChange={setOpen}>
                <DialogContent className="sm:max-w-md" aria-describedby={undefined}>
                    <DialogTitle>{t('Keyboard shortcuts')}</DialogTitle>
                    <ul className="mt-4 space-y-2">
                        {shortcuts.map((item) => (
                            <li key={item.keys} className="flex items-center justify-between gap-4 text-sm">
                                <span className="text-zinc-600 dark:text-zinc-400">{t(item.label)}</span>
                                <kbd className="rounded border border-zinc-200 bg-zinc-50 px-1.5 py-0.5 font-mono text-xs text-zinc-700 dark:border-zinc-700 dark:bg-zinc-800 dark:text-zinc-300">
                                    {item.keys}
                                </kbd>
                            </li>
                        ))}
                    </ul>
                </DialogContent>
            </Dialog>
        </>
    );
}
