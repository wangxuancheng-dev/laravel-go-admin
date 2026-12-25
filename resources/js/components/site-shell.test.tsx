import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vite-plus/test';

import { SiteShell } from '@/components/site-shell';
import { setLocale } from '@/lib/i18n';

const page = vi.hoisted(() => ({ component: 'public/Home', url: '/', props: { name: 'Acme', support_page: true } }));

vi.mock('@inertiajs/react', async (original) => ({
    ...(await original<typeof import('@inertiajs/react')>()),
    usePage: () => page,
    Link: ({ children, href }: { children: React.ReactNode; href: string }) => <a href={href}>{children}</a>,
}));

const chatButton = () => screen.queryByRole('button', { name: /Contact support/ });

describe('the chat button on visitor pages', () => {
    void setLocale('en');
    afterEach(() => {
        cleanup();
        vi.restoreAllMocks();
        page.component = 'public/Home';
        page.props.support_page = true;
    });

    it('opens the chat in its own window and shows what it reports unread', () => {
        const open = vi.spyOn(window, 'open').mockReturnValue(null);
        render(<SiteShell>Hi</SiteShell>);

        fireEvent.click(chatButton()!);
        expect(open.mock.calls[0][0]).toMatch(/^\/support\?from=/);

        const report = (origin: string, count: number) =>
            act(() => {
                window.dispatchEvent(new MessageEvent('message', { origin, data: { type: 'support-unread', count } }));
            });
        report('https://elsewhere.example', 9);
        expect(screen.queryByText('9')).toBeNull();
        report(window.location.origin, 3);
        expect(screen.getByText('3')).toBeTruthy();
    });

    it('is absent while support is off, and where the address holds a reset token', () => {
        page.props.support_page = false;
        render(<SiteShell>Hi</SiteShell>);
        expect(chatButton()).toBeNull();
        cleanup();

        page.props.support_page = true;
        page.component = 'public/members/ResetPassword';
        render(<SiteShell>Hi</SiteShell>);
        expect(chatButton()).toBeNull();
    });
});
