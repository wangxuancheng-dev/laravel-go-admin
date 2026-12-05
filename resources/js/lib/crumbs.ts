import { matchMenu } from '@/lib/console-tabs';
import type { MenuItem } from '@/types';

export type Crumb = { label: string; href?: string };

function leafLabel(path: string, menuHref: string, translate: (key: string) => string): string | null {
    if (path === menuHref) return null;
    if (path.endsWith('/create')) return translate('Create');
    if (path.endsWith('/edit')) return translate('Edit');
    if (path.startsWith(`${menuHref}/`)) return translate('Details');
    return null;
}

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
    const autoLeaf = current ? leafLabel(path, current.href, translate) : null;
    const leaf = title && current?.href !== path && path !== homeHref ? title : autoLeaf;

    const crumbs = [
        { label: consoleLabel, href: homeHref },
        current && current.href !== homeHref ? { label: translate(current.title), href: current.href } : null,
        leaf ? { label: leaf } : null,
    ].filter(Boolean) as Crumb[];

    if (title) {
        return crumbs.filter((crumb, index) => !(index === crumbs.length - 1 && crumb.label === title));
    }
    return crumbs;
}
