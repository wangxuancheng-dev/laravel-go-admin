import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vite-plus/test';

import { setLocale } from '@/lib/i18n';

const page = vi.hoisted(() => {
    // The app names itself before the page's scripts run.
    Object.defineProperty(navigator, 'userAgent', {
        configurable: true,
        value: 'Mozilla/5.0 (Linux; Android 15) MemberApp/1 push/jpush store/china build/3',
    });
    return { props: { app_stores: {} as Record<string, { url: string; build: number }> } };
});
vi.mock('@inertiajs/react', async (original) => ({
    ...(await original<typeof import('@inertiajs/react')>()),
    usePage: () => page,
}));

const { AppUpdateNotice } = await import('@/components/app-update-notice');
const notice = () => screen.queryByRole('status');
const publish = (build: number, store = 'china') => {
    cleanup();
    page.props.app_stores = { [store]: { url: 'https://store.test/app', build } };
    render(<AppUpdateNotice />);
};

void setLocale('en');
afterEach(() => {
    cleanup();
    localStorage.clear();
});

it("asks for an update only once this phone's own store has a newer build", () => {
    publish(3);
    expect(notice()).toBeNull();
    publish(9, 'google');
    expect(notice()).toBeNull();
    publish(4);
    expect(screen.getByRole('link', { name: 'Update' }).getAttribute('href')).toBe('https://store.test/app');
});

it('stays away once dismissed, until the next build', () => {
    publish(4);
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }));
    expect(notice()).toBeNull();
    publish(4);
    expect(notice()).toBeNull();
    publish(5);
    expect(notice()).toBeTruthy();
});
