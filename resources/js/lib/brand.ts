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
