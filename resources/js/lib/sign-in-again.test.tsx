import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeAll, beforeEach, expect, it, vi } from 'vite-plus/test';

import { SignInAgain } from '@/components/sign-in-again';
import { setLocale } from '@/lib/i18n';

const START = 1_700_000_000_000;
const MINUTE = 60_000;
const { page, router } = vi.hoisted(() => ({
    page: { props: {} as Record<string, unknown> },
    router: { reload: vi.fn(), post: vi.fn() },
}));
vi.mock('@inertiajs/react', () => ({ usePage: () => page, router }));

const button = (name: string) => screen.queryByRole('button', { name });
const signIn = (aged: boolean, until = START + MINUTE) => ({ aged, until, ends: until + 30 * MINUTE });

beforeAll(async () => setLocale('en'));
beforeEach(() => {
    vi.useFakeTimers({ now: START });
    page.props = { sign_in: signIn(false) };
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
    vi.useRealTimers();
});

it('asks the server when due, can wait, and asks again when the grace ends', () => {
    const view = render(<SignInAgain />);
    expect(router.reload).not.toHaveBeenCalled();
    act(() => void vi.advanceTimersByTime(MINUTE));
    expect(router.reload).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('dialog')).toBeNull();

    page.props = { sign_in: signIn(true) };
    view.rerender(<SignInAgain />);
    fireEvent.click(button('Later')!);
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.queryByText('Your sign-in ends in 30 min.')).not.toBeNull();
    fireEvent.click(button('Sign in again')!);
    expect(router.post).toHaveBeenCalledWith('/login/again', {}, expect.anything());

    act(() => void vi.advanceTimersByTime(30 * MINUTE));
    expect(router.reload).toHaveBeenCalledTimes(2);
});

it('shows nothing by the clock alone, such as on a page Back restored with an old expiry', () => {
    page.props = { sign_in: signIn(false, START - 24 * 60 * MINUTE) };
    render(<SignInAgain />);
    expect(router.reload).toHaveBeenCalledWith({ only: ['sign_in'] });
    expect(screen.queryByRole('dialog')).toBeNull();
});

it('offers an impersonated session no sign-in', () => {
    page.props = { sign_in: signIn(true, START), impersonating: { email: 'a@example.com' } };
    render(<SignInAgain />);
    expect(button('Later')).not.toBeNull();
    expect(button('Sign in again')).toBeNull();
});
