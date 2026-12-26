import { act, render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vite-plus/test';

import { ConsoleTabs } from '@/components/console-tabs';
import { touchConsoleTab } from '@/lib/console-tabs';
import { englishOf, setLocale, translate } from '@/lib/i18n';

vi.mock('@inertiajs/react', () => ({
    Link: ({ href, children }: { href: string; children: React.ReactNode }) => <a href={href}>{children}</a>,
    router: { visit: vi.fn(), reload: vi.fn() },
}));

it('shows every tab in the current language, whatever it was opened in', async () => {
    await setLocale('zh');
    touchConsoleTab('test', '/admin/support/settings', englishOf('客服设置'));
    const view = (homeTitle: string) => (
        <ConsoleTabs
            consoleKey="test"
            url="/admin/users/create"
            menus={[{ title: 'Users', href: '/admin/users', icon: 'Users' }]}
            homeHref="/admin/dashboard"
            homeTitle={homeTitle}
        />
    );
    const { rerender } = render(view(translate('zh', 'Dashboard')));
    expect(screen.getAllByText('客服设置').length).toBeGreaterThan(0);
    expect(screen.getAllByText('创建 · 用户').length).toBeGreaterThan(0);

    await act(() => setLocale('en'));
    rerender(view('Dashboard'));
    expect(screen.getAllByText('Support settings').length).toBeGreaterThan(0);
    expect(screen.getAllByText('Create · Users').length).toBeGreaterThan(0);
    expect(screen.queryByText('客服设置')).toBeNull();
});
