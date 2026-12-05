import { describe, expect, it } from 'vitest';

import { buildCrumbs } from '@/lib/crumbs';
import type { MenuItem } from '@/types';

const menus: MenuItem[] = [
    { title: 'Dashboard', href: '/dashboard', icon: 'LayoutDashboard' },
    { title: 'Users', href: '/users', icon: 'Users' },
];

const translate = (key: string) => key;

describe('buildCrumbs', () => {
    it('adds Create/Edit/Details leaves under the menu item', () => {
        expect(
            buildCrumbs({
                path: '/users/create',
                menus,
                consoleLabel: 'Admin',
                homeHref: '/dashboard',
                translate,
            }).map((c) => c.label),
        ).toEqual(['Admin', 'Users', 'Create']);

        expect(
            buildCrumbs({
                path: '/users/3/edit',
                menus,
                consoleLabel: 'Admin',
                homeHref: '/dashboard',
                translate,
            }).map((c) => c.label),
        ).toEqual(['Admin', 'Users', 'Edit']);

        expect(
            buildCrumbs({
                path: '/users/3',
                menus,
                consoleLabel: 'Admin',
                homeHref: '/dashboard',
                translate,
            }).map((c) => c.label),
        ).toEqual(['Admin', 'Users', 'Details']);
    });

    it('keeps list pages at two levels', () => {
        expect(
            buildCrumbs({
                path: '/users',
                menus,
                consoleLabel: 'Admin',
                homeHref: '/dashboard',
                translate,
            }).map((c) => c.label),
        ).toEqual(['Admin', 'Users']);
    });
});
