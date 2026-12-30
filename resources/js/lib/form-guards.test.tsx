import { act, cleanup, render, screen } from '@testing-library/react';
import type { PropsWithChildren } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test';

import { ConfirmProvider } from '@/components/confirm-dialog';
import { useDiscardConfirm, useUnsavedChanges } from '@/lib/form-guards';
import { setLocale } from '@/lib/i18n';

type Listener = (event: { detail: { visit: Record<string, unknown> } }) => boolean | void;
let listeners: Listener[] = [];
const visit = vi.fn();
vi.mock('@inertiajs/react', () => ({
    router: {
        on: (_: string, listener: Listener) => {
            listeners.push(listener);
            return () => (listeners = listeners.filter((l) => l !== listener));
        },
        visit: (...args: unknown[]) => visit(...args),
    },
}));

function Form({ dirty }: { dirty: boolean }) {
    useUnsavedChanges(dirty);
    return null;
}

const wrapper = ({ children }: PropsWithChildren) => <ConfirmProvider>{children}</ConfirmProvider>;
// Like Inertia: the visit is cancelled when any listener returns false.
const navigate = (method: string, extra: Record<string, unknown> = {}) => {
    const event = { detail: { visit: { method, only: [], async: false, url: new URL('http://x/users'), ...extra } } };
    const results = listeners.map((listener) => listener(event));
    return results.includes(false) ? false : undefined;
};

describe('useUnsavedChanges', () => {
    beforeEach(() => visit.mockClear());
    afterEach(cleanup);
    void setLocale('en');

    it('does nothing while the form is clean', () => {
        render(<Form dirty={false} />, { wrapper });
        expect(listeners).toHaveLength(0);
    });

    it('lets the form save and partial reloads through', () => {
        render(<Form dirty />, { wrapper });
        expect(navigate('put')).toBeUndefined();
        expect(navigate('get', { only: ['tenant'] })).toBeUndefined();
    });

    it('holds a link visit until the user confirms leaving', async () => {
        render(<Form dirty />, { wrapper });
        let result: boolean | void = undefined;
        act(() => {
            result = navigate('get');
        });
        expect(result).toBe(false);

        await act(async () => screen.getByRole('button', { name: 'Leave page' }).click());
        expect(visit).toHaveBeenCalledTimes(1);
    });

    it('asks once when several forms on the page have edits', async () => {
        render(
            <>
                <Form dirty />
                <Form dirty />
            </>,
            { wrapper },
        );
        let result: boolean | void = undefined;
        act(() => {
            result = navigate('get');
        });
        expect(result).toBe(false);
        expect(screen.getAllByRole('button', { name: 'Leave page' })).toHaveLength(1);
    });
});

describe('useDiscardConfirm', () => {
    afterEach(cleanup);

    function Dialog({ dirty, onClose }: { dirty: boolean; onClose: () => void }) {
        const discard = useDiscardConfirm(dirty);
        return <button onClick={() => void discard(onClose)}>Close</button>;
    }

    it('closes a clean form at once and a dirty one after a yes', async () => {
        const onClose = vi.fn();
        const { rerender } = render(<Dialog dirty={false} onClose={onClose} />, { wrapper });
        await act(async () => screen.getByRole('button', { name: 'Close' }).click());
        expect(onClose).toHaveBeenCalledTimes(1);

        rerender(<Dialog dirty onClose={onClose} />);
        await act(async () => screen.getByRole('button', { name: 'Close' }).click());
        expect(onClose).toHaveBeenCalledTimes(1);
        await act(async () => screen.getByRole('button', { name: 'Discard' }).click());
        expect(onClose).toHaveBeenCalledTimes(2);
    });
});
