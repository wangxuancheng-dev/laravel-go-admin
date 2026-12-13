import { usePage } from '@inertiajs/react';
import { Check, Monitor, Moon, Sun } from 'lucide-react';
import { useEffect, useState } from 'react';

import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuLabel,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { brandColors } from '@/lib/brand';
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
            <div role="radiogroup" aria-label={t('Accent color')} className="flex flex-wrap gap-1 px-2 pt-1 pb-2">
                {brandColors.map((color) => {
                    const id = color.id || 'neutral';
                    const checked = accent === id;
                    return (
                        <button
                            key={id}
                            type="button"
                            role="radio"
                            aria-checked={checked}
                            aria-label={t(color.label)}
                            title={t(color.label)}
                            onClick={() => choose(id)}
                            className={cn(
                                'flex size-6 items-center justify-center rounded-full border-2 focus-visible:ring-2 focus-visible:ring-primary/50 focus-visible:outline-none',
                                checked ? 'border-zinc-900 dark:border-zinc-50' : 'border-transparent',
                            )}
                        >
                            <span className={cn('size-4 rounded-full', color.swatch)} />
                        </button>
                    );
                })}
            </div>
        </>
    );
}
