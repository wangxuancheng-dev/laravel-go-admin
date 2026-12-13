import { router } from '@inertiajs/react';
import { Check, Languages } from 'lucide-react';

import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { getLocale, type Locale, localeOptions, setLocale, useLocale, useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';

/**
 * Switches the UI language, then reloads the page's props: copy the server
 * wrote (notifications, flash) follows, and the server records the language
 * for mail sent later.
 */
export async function switchLocale(locale: Locale) {
    if (locale === getLocale()) return;
    await setLocale(locale);
    router.reload();
}

export function LocaleSwitcher({ className }: { className?: string }) {
    const t = useT();
    const locale = useLocale();
    const currentLabel = localeOptions.find((option) => option.id === locale)?.label ?? locale;

    return (
        <DropdownMenu>
            <DropdownMenuTrigger asChild>
                <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className={cn('h-8 w-8', className)}
                    aria-label={t(currentLabel)}
                    title={t(currentLabel)}
                >
                    <Languages className="h-4 w-4" />
                </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
                {localeOptions.map((option) => (
                    <DropdownMenuItem key={option.id} onSelect={() => void switchLocale(option.id)}>
                        <span className="flex-1">{t(option.label)}</span>
                        <Check className={cn('h-4 w-4', option.id === locale ? 'opacity-100' : 'opacity-0')} />
                    </DropdownMenuItem>
                ))}
            </DropdownMenuContent>
        </DropdownMenu>
    );
}
