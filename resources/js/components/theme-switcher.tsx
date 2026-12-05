import { Check, Monitor, Moon, Sun } from 'lucide-react';

import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { useT } from '@/lib/i18n';
import { setTheme, useTheme, type Theme } from '@/lib/theme';
import { cn } from '@/lib/utils';

const options: {
    id: Theme;
    labelKey: 'Light' | 'Dark' | 'System';
    icon: typeof Sun;
}[] = [
    { id: 'light', labelKey: 'Light', icon: Sun },
    { id: 'dark', labelKey: 'Dark', icon: Moon },
    { id: 'system', labelKey: 'System', icon: Monitor },
];

export function ThemeSwitcher({ className }: { className?: string }) {
    const t = useT();
    const theme = useTheme();
    const ActiveIcon = options.find((option) => option.id === theme)?.icon ?? Monitor;

    return (
        <DropdownMenu>
            <DropdownMenuTrigger asChild>
                <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className={cn('h-8 w-8', className)}
                    aria-label={t('Theme')}
                    title={t('Theme')}
                >
                    <ActiveIcon className="h-4 w-4" />
                </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
                {options.map((option) => (
                    <DropdownMenuItem key={option.id} onSelect={() => setTheme(option.id)}>
                        <option.icon className="h-4 w-4" />
                        <span className="flex-1">{t(option.labelKey)}</span>
                        <Check className={cn('h-4 w-4', option.id === theme ? 'opacity-100' : 'opacity-0')} />
                    </DropdownMenuItem>
                ))}
            </DropdownMenuContent>
        </DropdownMenu>
    );
}
