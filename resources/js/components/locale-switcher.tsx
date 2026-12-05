import { Check, Languages } from 'lucide-react';

import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { setLocale, useLocale, useT, type Locale } from '@/lib/i18n';
import { cn } from '@/lib/utils';

const locales: { id: Locale; labelKey: 'English' | 'Chinese' }[] = [
    { id: 'en', labelKey: 'English' },
    { id: 'zh', labelKey: 'Chinese' },
];

export function LocaleSwitcher({ className }: { className?: string }) {
    const t = useT();
    const locale = useLocale();

    return (
        <DropdownMenu>
            <DropdownMenuTrigger asChild>
                <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className={cn('h-8 w-8', className)}
                    aria-label={locale === 'zh' ? t('Chinese') : t('English')}
                    title={locale === 'zh' ? t('Chinese') : t('English')}
                >
                    <Languages className="h-4 w-4" />
                </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
                {locales.map((option) => (
                    <DropdownMenuItem key={option.id} onSelect={() => setLocale(option.id)}>
                        <span className="flex-1">{t(option.labelKey)}</span>
                        <Check className={cn('h-4 w-4', option.id === locale ? 'opacity-100' : 'opacity-0')} />
                    </DropdownMenuItem>
                ))}
            </DropdownMenuContent>
        </DropdownMenu>
    );
}
