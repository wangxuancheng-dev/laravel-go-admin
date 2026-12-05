import { Search } from 'lucide-react';

import { OPEN_COMMAND_PALETTE } from '@/components/command-palette';
import { KeyboardShortcutsButton } from '@/components/keyboard-shortcuts';
import { LocaleSwitcher } from '@/components/locale-switcher';
import { NotificationBell } from '@/components/notification-bell';
import { ThemeSwitcher } from '@/components/theme-switcher';
import { TimezoneSwitcher } from '@/components/timezone-switcher';
import { Button } from '@/components/ui/button';
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';
import { useT } from '@/lib/i18n';

export function HeaderTools() {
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
            <TimezoneSwitcher />
            <LocaleSwitcher />
            <ThemeSwitcher />
            <KeyboardShortcutsButton />
        </div>
    );
}
