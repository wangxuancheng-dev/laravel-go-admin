import { Check, Clock } from 'lucide-react';

import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { useT } from '@/lib/i18n';
import { setTimezone, timezoneLabel, timezoneOptions, useTimezone } from '@/lib/timezone';
import { cn } from '@/lib/utils';

export function TimezoneSwitcher({ className }: { className?: string }) {
    const t = useT();
    const timezone = useTimezone();

    return (
        <DropdownMenu>
            <DropdownMenuTrigger asChild>
                <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className={cn('h-8 w-8', className)}
                    aria-label={t('Timezone') + ': ' + timezoneLabel(timezone)}
                    title={t('Timezone') + ': ' + timezoneLabel(timezone)}
                >
                    <Clock className="h-4 w-4" />
                </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
                {timezoneOptions.map((option) => (
                    <DropdownMenuItem key={option.id} onSelect={() => setTimezone(option.id)}>
                        <span className="flex-1">{option.label}</span>
                        <Check className={cn('h-4 w-4', option.id === timezone ? 'opacity-100' : 'opacity-0')} />
                    </DropdownMenuItem>
                ))}
            </DropdownMenuContent>
        </DropdownMenu>
    );
}
