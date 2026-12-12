import { act, cleanup, render, screen } from '@testing-library/react';
import type { PropsWithChildren } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test';

import { ConfirmProvider } from '@/components/confirm-dialog';
import { useUnsavedChanges } from '@/lib/form-guards';
import { setLocale } from '@/lib/i18n';

type Listener = (event: { detail: { visit: Record<string, unknown> } }) => boolean | void;
let before: Listener | null = null;
const visit = vi.fn();
vi.mock('@inertiajs/react', () => ({
    router: {
        on: (_: string, listener: Listener) => {
            before = listener;
            return () => (before = null);
        },
        visit: (...args: unknown[]) => visit(...args),
    },
}));

function Form({ dirty }: { dirty: boolean }) {
    useUnsavedChanges(dirty);
    return null;
}

const wrapper = ({ children }: PropsWithChildren) => <ConfirmProvider>{children}</ConfirmProvider>;
const navigate = (method: string, extra: Record<string, unknown> = {}) =>
    before?.({ detail: { visit: { method, only: [], async: false, url: new URL('http://x/users'), ...extra } } });

describe('useUnsavedChanges', () => {
    beforeEach(() => visit.mockClear());
    afterEach(cleanup);
    void setLocale('en');

    it('does nothing while the form is clean', () => {
        render(<Form dirty={false} />, { wrapper });
        expect(before).toBeNull();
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
});
