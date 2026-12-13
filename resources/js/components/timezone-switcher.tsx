import { Check, Clock } from 'lucide-react';

import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { useT } from '@/lib/i18n';
import { usePreferences } from '@/lib/preferences';
import { timezoneLabel, timezoneOptions, useTimezone } from '@/lib/timezone';
import { cn } from '@/lib/utils';

export function TimezoneSwitcher({ className }: { className?: string }) {
    const t = useT();
    const timezone = useTimezone();
    const { chooseTimezone } = usePreferences();
    const label = timezoneLabel(timezone);

    return (
        <DropdownMenu>
            <DropdownMenuTrigger asChild>
                <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    className={cn('h-8 gap-1.5 px-2 font-medium tabular-nums', className)}
                    aria-label={t('Timezone') + ': ' + label}
                    title={t('Timezone') + ': ' + label}
                >
                    <Clock className="h-4 w-4" />
                    <span>{label}</span>
                </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
                {timezoneOptions.map((option) => (
                    <DropdownMenuItem key={option.id} onSelect={() => chooseTimezone(option.id)}>
                        <span className="flex-1">{option.label}</span>
                        <Check className={cn('h-4 w-4', option.id === timezone ? 'opacity-100' : 'opacity-0')} />
                    </DropdownMenuItem>
                ))}
            </DropdownMenuContent>
        </DropdownMenu>
    );
}
