import { usePage } from '@inertiajs/react';
import { type ClassValue, clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';

import type { SharedProps } from '@/types';

export function cn(...inputs: ClassValue[]) {
    return twMerge(clsx(inputs));
}

/** Lowercase letters, digits and single dashes, as the server's slug rules expect. */
export function slugify(value: string) {
    return value
        .toLowerCase()
        .replace(/[^a-z0-9]+/g, '-')
        .replace(/^-+|-+$/g, '');
}

/** The current console's path prefix: '/admin' for a tenant, '/platform' for the platform. */
export function useBase() {
    return usePage<SharedProps>().props.base;
}

/** Mirrors the server's check: administrators hold every permission. Hides UI only; routes enforce access. */
export function useCan() {
    const { auth } = usePage<SharedProps>().props;
    return (slug: string) => Boolean(auth.is_admin || auth.permissions.includes(slug));
}

/** The plan's name, or its slug for a plan that no longer exists. */
export function planName(plans: { slug: string; name: string }[], slug: string) {
    return plans.find((plan) => plan.slug === slug)?.name ?? slug;
}
