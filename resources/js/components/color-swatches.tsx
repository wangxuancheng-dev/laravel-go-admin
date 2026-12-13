import { brandColors } from '@/lib/brand';
import { useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';

/**
 * The brand colour presets as a row of round swatches. value is a brandColors
 * id ('' is neutral), or null when none is picked.
 */
export function ColorSwatches({
    value,
    onChange,
    size = 'md',
    disabled = false,
    ...aria
}: {
    value: string | null;
    onChange: (id: string) => void;
    size?: 'sm' | 'md';
    disabled?: boolean;
} & ({ 'aria-label': string } | { 'aria-labelledby': string })) {
    const t = useT();
    return (
        <div role="radiogroup" {...aria} className={cn('flex flex-wrap', size === 'sm' ? 'gap-1' : 'gap-2')}>
            {brandColors.map((color) => {
                const checked = value === color.id;
                return (
                    <button
                        key={color.id || 'neutral'}
                        type="button"
                        role="radio"
                        aria-checked={checked}
                        aria-label={t(color.label)}
                        title={t(color.label)}
                        disabled={disabled}
                        onClick={() => onChange(color.id)}
                        className={cn(
                            'flex items-center justify-center rounded-full border-2 transition-colors focus-visible:ring-2 focus-visible:ring-primary/50 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50',
                            size === 'sm' ? 'size-6' : 'size-8',
                            checked ? 'border-zinc-900 dark:border-zinc-50' : 'border-transparent',
                        )}
                    >
                        <span className={cn('rounded-full', size === 'sm' ? 'size-4' : 'size-6', color.swatch)} />
                    </button>
                );
            })}
        </div>
    );
}
