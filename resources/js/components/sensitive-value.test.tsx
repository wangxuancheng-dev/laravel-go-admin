import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vite-plus/test';

import { SensitiveValue } from '@/components/sensitive-value';
import { setLocale } from '@/lib/i18n';

const page = vi.hoisted(() => ({ props: { auth: { user: null, is_admin: false, permissions: [] as string[] } } }));

vi.mock('@inertiajs/react', async (original) => ({
    ...(await original<typeof import('@inertiajs/react')>()),
    usePage: () => page,
}));

const show = () => screen.queryByRole('button', { name: 'Show in full' });
const phone = (value: string) => <SensitiveValue type="member" id={7} field="phone" value={value} />;

void setLocale('en');
afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    page.props.auth.permissions = [];
});

it('offers to show a masked value only to people who may', async () => {
    render(phone('138****5678'));
    expect(show()).toBeNull();
    cleanup();

    page.props.auth.permissions = ['privacy.reveal'];
    render(phone('13812345678'));
    expect(show()).toBeNull();
    cleanup();

    const fetch = vi.fn(() => Promise.resolve(Response.json({ value: '13812345678' })));
    vi.stubGlobal('fetch', fetch);
    render(phone('138****5678'));
    fireEvent.click(show()!);
    expect(await screen.findByText('13812345678')).toBeTruthy();
    expect(fetch).toHaveBeenCalledOnce();
});
