import { matchMenu } from '@/lib/console-tabs';
import type { MenuItem } from '@/types';

export type Crumb = { label: string; href?: string };

/** Shared trail for the shell header and optional page overrides. */
export function buildCrumbs({
    path,
    title,
    menus,
    consoleLabel,
    homeHref,
    translate,
    breadcrumbs,
}: {
    path: string;
    title?: string;
    menus: MenuItem[];
    consoleLabel: string;
    homeHref: string;
    translate: (key: string) => string;
    breadcrumbs?: Crumb[];
}): Crumb[] {
    if (breadcrumbs) return breadcrumbs;

    const current = matchMenu(path, menus);
    const crumbs = [
        { label: consoleLabel, href: homeHref },
        current && current.href !== homeHref ? { label: translate(current.title), href: current.href } : null,
        title && current?.href !== path && path !== homeHref ? { label: title } : null,
    ].filter(Boolean) as Crumb[];

    if (title) {
        return crumbs.filter((crumb, index) => !(index === crumbs.length - 1 && crumb.label === title));
    }
    return crumbs;
}
