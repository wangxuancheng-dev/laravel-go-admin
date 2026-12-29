import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vite-plus/test';

import { InstallAppButton } from '@/components/install-app-button';
import { setLocale } from '@/lib/i18n';

const page = vi.hoisted(() => ({ props: { app_stores: {} as Record<string, { url: string; build: number }> } }));
vi.mock('@inertiajs/react', async (original) => ({
    ...(await original<typeof import('@inertiajs/react')>()),
    usePage: () => page,
}));

const safari = 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) Version/18.0 Mobile/15E148 Safari/604.1';
const weChat = 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) Mobile/15E148 MicroMessenger/8.0';
const button = () => screen.queryByRole('button', { name: 'Add to home screen' });

void setLocale('en');
afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    page.props.app_stores = {};
});

it('opens the prompt the browser offers, once', () => {
    render(<InstallAppButton />);
    expect(button()).toBeNull();

    const prompt = vi.fn(() => Promise.resolve());
    act(() => void window.dispatchEvent(Object.assign(new Event('beforeinstallprompt'), { prompt })));
    fireEvent.click(button()!);
    expect(prompt).toHaveBeenCalledOnce();
    expect(button()).toBeNull();
});

it('explains the steps in Safari on an iPhone, but not inside WeChat', () => {
    const agent = vi.spyOn(navigator, 'userAgent', 'get').mockReturnValue(safari);
    render(<InstallAppButton />);
    fireEvent.click(button()!);
    expect(screen.getByText(/Tap the Share button/)).toBeTruthy();
    cleanup();

    agent.mockReturnValue(weChat);
    render(<InstallAppButton />);
    expect(button()).toBeNull();
});

it("offers the workspace's own app for this phone's store instead", () => {
    page.props.app_stores = { ios: { url: 'https://apps.apple.com/app/id1', build: 1 } };
    const agent = vi.spyOn(navigator, 'userAgent', 'get').mockReturnValue(safari);
    render(<InstallAppButton />);
    expect(screen.getByRole('link', { name: 'Download the app' }).getAttribute('href')).toBe(
        'https://apps.apple.com/app/id1',
    );
    expect(button()).toBeNull();
    cleanup();

    agent.mockReturnValue('Mozilla/5.0 (Linux; Android 15) Chrome/130 Mobile Safari/537.36');
    render(<InstallAppButton />);
    expect(screen.queryByRole('link')).toBeNull();
});
