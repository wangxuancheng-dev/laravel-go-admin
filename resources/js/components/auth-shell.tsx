import type { ReactNode } from 'react';

import { LocaleSwitcher } from '@/components/locale-switcher';
import { ThemeSwitcher } from '@/components/theme-switcher';
import { TimezoneSwitcher } from '@/components/timezone-switcher';

export function AuthShell({ children, showTimezone = false }: { children: ReactNode; showTimezone?: boolean }) {
    return (
        <div className="relative flex min-h-screen items-center justify-center bg-zinc-100 px-4 dark:bg-zinc-800">
            <div className="absolute top-3 right-3 flex items-center gap-0.5 sm:top-4 sm:right-4">
                {showTimezone ? <TimezoneSwitcher /> : null}
                <LocaleSwitcher />
                <ThemeSwitcher />
            </div>
            <div className="w-full max-w-md">{children}</div>
        </div>
    );
}
