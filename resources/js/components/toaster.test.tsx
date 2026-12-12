import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vite-plus/test';

import { Toaster } from '@/components/toaster';
import { setLocale } from '@/lib/i18n';
import { TOAST_MS, toast } from '@/lib/toast';

describe('Toaster', () => {
    afterEach(() => {
        cleanup();
        vi.useRealTimers();
    });
    void setLocale('en');

    it('hides a success toast after a few seconds', () => {
        vi.useFakeTimers();
        render(<Toaster />);
        act(() => toast.success('User created.'));
        expect(screen.getByRole('status').textContent).toBe('User created.');

        act(() => {
            vi.advanceTimersByTime(TOAST_MS);
        });
        expect(screen.queryByRole('status')).toBeNull();
    });

    it('keeps an error until it is dismissed', () => {
        vi.useFakeTimers();
        render(<Toaster />);
        act(() => toast.error('Suspend the tenant first.'));

        act(() => {
            vi.advanceTimersByTime(TOAST_MS * 3);
        });
        expect(screen.getByRole('alert').textContent).toBe('Suspend the tenant first.');

        fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }));
        expect(screen.queryByRole('alert')).toBeNull();
    });

    it('ignores messages when no Toaster is mounted', () => {
        toast.error('Nobody sees this.');
        render(<Toaster />);
        expect(screen.queryByRole('alert')).toBeNull();
    });
});
