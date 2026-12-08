import type { ReactNode } from 'react';

import { LocaleSwitcher } from '@/components/locale-switcher';
import { ThemeSwitcher } from '@/components/theme-switcher';
import { TimezoneSwitcher } from '@/components/timezone-switcher';

export function AuthShell({ children, showTimezone = false }: { children: ReactNode; showTimezone?: boolean }) {
    return (
        <div className="relative flex min-h-screen items-center justify-center bg-white px-4 py-16 dark:bg-zinc-950">
            <div className="absolute top-3 right-3 flex items-center gap-0.5 sm:top-4 sm:right-4">
                {showTimezone ? <TimezoneSwitcher /> : null}
                <LocaleSwitcher />
                <ThemeSwitcher />
            </div>
            <div className="w-full max-w-sm [&_[data-slot=card]]:border-0 [&_[data-slot=card]]:bg-transparent [&_[data-slot=card]]:shadow-none">
                {children}
            </div>
        </div>
    );
}
