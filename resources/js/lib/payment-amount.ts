export function amountRange({ min_amount, max_amount }: { min_amount: number; max_amount: number }) {
    if (min_amount && max_amount) return min_amount === max_amount ? String(min_amount) : `${min_amount}–${max_amount}`;
    if (min_amount) return `≥ ${min_amount}`;
    if (max_amount) return `≤ ${max_amount}`;
    return '';
}
