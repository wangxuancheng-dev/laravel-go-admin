import { Maximize2, Minimize2 } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';
import { useT } from '@/lib/i18n';
import { setShellWidth, useShellWidth } from '@/lib/shell-width';
import { cn } from '@/lib/utils';

/** Toggles the admin shell between a capped width and near full-bleed. */
export function ShellWidthSwitcher({ className }: { className?: string }) {
    const t = useT();
    const width = useShellWidth();
    const full = width === 'full';
    const label = full ? t('Comfortable width') : t('Full width');

    return (
        <Tooltip>
            <TooltipTrigger asChild>
                <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className={cn('h-8 w-8', className)}
                    aria-label={label}
                    aria-pressed={full}
                    onClick={() => setShellWidth(full ? 'comfortable' : 'full')}
                >
                    {full ? <Minimize2 className="h-4 w-4" /> : <Maximize2 className="h-4 w-4" />}
                </Button>
            </TooltipTrigger>
            <TooltipContent>{label}</TooltipContent>
        </Tooltip>
    );
}
