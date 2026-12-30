import { describe, expect, it } from 'vitest';

import {
    closeConsoleTabsToLeft,
    closeConsoleTabsToRight,
    getConsoleTabs,
    matchMenu,
    menuActive,
    tabTitleFor,
    touchConsoleTab,
} from '@/lib/console-tabs';
import type { MenuItem } from '@/types';

const menus: MenuItem[] = [
    { title: 'Dashboard', href: '/dashboard', icon: 'LayoutDashboard' },
    { title: 'Users', href: '/users', icon: 'Users' },
    { title: 'Roles', href: '/roles', icon: 'Shield' },
    { title: 'Dictionaries', href: '/dictionaries', icon: 'BookMarked' },
    { title: 'Billing', href: '/billing', icon: 'CreditCard' },
    { title: 'My plan', href: '/billing/plan', icon: 'Layers' },
];

const translate = (key: string) => key;

describe('console tabs', () => {
    it('matches the longest menu prefix', () => {
        expect(matchMenu('/users/1/edit', menus)?.href).toBe('/users');
        expect(matchMenu('/roles', menus)?.href).toBe('/roles');
        expect(matchMenu('/dashboard', menus)?.href).toBe('/dashboard');
        expect(matchMenu('/billing/plan', menus)?.href).toBe('/billing/plan');
    });

    it('activates only the best menu match', () => {
        expect(menuActive('/billing/plan', '/billing/plan', menus)).toBe(true);
        expect(menuActive('/billing/plan', '/billing', menus)).toBe(false);
        expect(menuActive('/users/3/edit', '/users', menus)).toBe(true);
    });

    it('builds titles for list and nested pages', () => {
        expect(tabTitleFor('/users', menus, translate)).toBe('Users');
        expect(tabTitleFor('/users/create', menus, translate)).toBe('Create · Users');
        expect(tabTitleFor('/users/3/edit', menus, translate)).toBe('Edit · Users');
        expect(tabTitleFor('/dictionaries/3', menus, translate)).toBe('Dictionaries');
        expect(tabTitleFor('/dictionaries/3', menus, translate, 'Order status')).toBe('Order status');
        expect(tabTitleFor('/users', menus, translate, 'All users')).toBe('Users');
        expect(tabTitleFor('/platform/payments/tenants/1/products', menus, translate)).toBe(
            '/platform/payments/tenants/1/products',
        );
        expect(tabTitleFor('/platform/payments/tenants/1/products', menus, translate, 'Tenant payment products')).toBe(
            'Tenant payment products',
        );
    });

    it('closes tabs to the left and right of a pivot', () => {
        const key = `test-${Math.random()}`;
        touchConsoleTab(key, '/a', 'A');
        touchConsoleTab(key, '/b', 'B');
        touchConsoleTab(key, '/c', 'C');
        closeConsoleTabsToLeft(key, '/b');
        expect(getConsoleTabs(key).map((tab) => tab.href)).toEqual(['/b', '/c']);
        closeConsoleTabsToRight(key, '/b');
        expect(getConsoleTabs(key).map((tab) => tab.href)).toEqual(['/b']);
    });

    it('keeps list filters on the tab href without opening a second tab', () => {
        const key = `test-${Math.random()}`;
        touchConsoleTab(key, '/users', 'Users');
        touchConsoleTab(key, '/users?q=ada&role_id=3', 'Users');
        expect(getConsoleTabs(key)).toEqual([{ href: '/users?q=ada&role_id=3', title: 'Users' }]);
        touchConsoleTab(key, '/roles?status=active', 'Roles');
        expect(getConsoleTabs(key).map((tab) => tab.href)).toEqual(['/users?q=ada&role_id=3', '/roles?status=active']);
    });
});
