import { usePage } from '@inertiajs/react';
import { Check, Monitor, Moon, Sun } from 'lucide-react';
import { useEffect, useState } from 'react';

import { ColorSwatches } from '@/components/color-swatches';
import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuLabel,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { useT } from '@/lib/i18n';
import { usePreferences } from '@/lib/preferences';
import { useTheme, type Theme } from '@/lib/theme';
import { cn } from '@/lib/utils';
import type { SharedProps } from '@/types';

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
    const { props } = usePage<SharedProps>();
    const { chooseTheme, chooseAccent } = usePreferences();
    const signedIn = Boolean(props.auth?.user);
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
            <DropdownMenuContent align="end" className="min-w-48">
                {options.map((option) => (
                    <DropdownMenuItem key={option.id} onSelect={() => chooseTheme(option.id)}>
                        <option.icon className="h-4 w-4" />
                        <span className="flex-1">{t(option.labelKey)}</span>
                        <Check className={cn('h-4 w-4', option.id === theme ? 'opacity-100' : 'opacity-0')} />
                    </DropdownMenuItem>
                ))}
                {signedIn ? (
                    <AccentPicker saved={props.user_preferences?.accent ?? ''} onChoose={chooseAccent} />
                ) : null}
            </DropdownMenuContent>
        </DropdownMenu>
    );
}

/**
 * The user's own accent: the workspace's brand colour unless they pick
 * another, including neutral to keep it black and white.
 */
function AccentPicker({ saved, onChoose }: { saved: string; onChoose: (accent: string | null) => void }) {
    const t = useT();
    const [accent, setAccent] = useState(saved);
    useEffect(() => setAccent(saved), [saved]);

    function choose(next: string) {
        setAccent(next);
        onChoose(next === '' ? null : next);
    }

    return (
        <>
            <DropdownMenuSeparator />
            <DropdownMenuLabel>{t('Accent color')}</DropdownMenuLabel>
            <DropdownMenuItem onSelect={() => choose('')}>
                <span className="flex-1">{t('Follow workspace')}</span>
                <Check className={cn('h-4 w-4', accent === '' ? 'opacity-100' : 'opacity-0')} />
            </DropdownMenuItem>
            <div className="px-2 pt-1 pb-2">
                <ColorSwatches
                    size="sm"
                    aria-label={t('Accent color')}
                    // The user's 'neutral' is the swatch with id ''; '' here means following the workspace.
                    value={accent === '' ? null : accent === 'neutral' ? '' : accent}
                    onChange={(id) => choose(id || 'neutral')}
                />
            </div>
        </>
    );
}
