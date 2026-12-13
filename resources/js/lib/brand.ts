/** Two-letter mark from Latin words in the app name (stable across zh/en UI locale). */
export function brandInitials(name: string): string {
    const parts = name
        .replace(/[^A-Za-z0-9]+/g, ' ')
        .trim()
        .split(/\s+/)
        .filter(Boolean);
    if (parts.length >= 2) {
        return `${parts[0][0] ?? ''}${parts[1][0] ?? ''}`.toUpperCase();
    }
    if (parts.length === 1) {
        const word = parts[0];
        return (word.length >= 2 ? word.slice(0, 2) : word.slice(0, 1)).toUpperCase();
    }
    return 'LG';
}

/**
 * Accent presets, in the order the settings form shows them. The ids match
 * BrandColors in modules/settings/setting.go and the data-accent rules in
 * app.css; '' is the neutral default. swatch spells out each shade so
 * Tailwind sees the class names.
 */
export const brandColors = [
    { id: '', label: 'Neutral', swatch: 'bg-zinc-900 dark:bg-zinc-50' },
    { id: 'blue', label: 'Blue', swatch: 'bg-blue-600 dark:bg-blue-400' },
    { id: 'indigo', label: 'Indigo', swatch: 'bg-indigo-600 dark:bg-indigo-400' },
    { id: 'violet', label: 'Violet', swatch: 'bg-violet-600 dark:bg-violet-400' },
    { id: 'emerald', label: 'Emerald', swatch: 'bg-emerald-700 dark:bg-emerald-400' },
    { id: 'rose', label: 'Rose', swatch: 'bg-rose-600 dark:bg-rose-400' },
    { id: 'orange', label: 'Orange', swatch: 'bg-orange-700 dark:bg-orange-400' },
] as const;

/** Points the primary colour tokens at a preset by setting data-accent on <html>. */
export function applyBrandColor(id: string | null | undefined) {
    if (typeof document === 'undefined') return;
    const root = document.documentElement;
    if (id && brandColors.some((color) => color.id === id)) root.dataset.accent = id;
    else delete root.dataset.accent;
}
