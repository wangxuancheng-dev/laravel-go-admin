import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vite-plus/test';

import { Toaster } from '@/components/toaster';
import { setLocale } from '@/lib/i18n';
import { promptForUpdates } from '@/lib/update-prompt';

const listeners: Record<string, (event: { detail: object }) => void> = {};
vi.mock('@inertiajs/react', () => ({
    router: {
        on: (name: string, listener: (event: { detail: object }) => void) => {
            listeners[name] = listener;
        },
    },
}));

const request = (visit: { async: boolean; poll?: boolean }, versionChange = true) =>
    act(() => {
        listeners.before({ detail: { visit } });
        listeners.location({ detail: { versionChange } });
    });
const shown = () => screen.queryByRole('button', { name: 'Refresh now' }) !== null;

describe('promptForUpdates', () => {
    beforeAll(async () => {
        await setLocale('en');
        promptForUpdates();
    });
    afterEach(() => {
        cleanup();
        vi.useRealTimers();
    });

    it('stays quiet when Inertia loads the page itself or the version is the same', () => {
        render(<Toaster />);
        request({ async: false });
        request({ async: true }, false);
        expect(shown()).toBe(false);
    });

    it('keeps polls quiet for a while after Later, but answers a manual refresh', () => {
        vi.useFakeTimers();
        render(<Toaster />);
        const later = () => fireEvent.click(screen.getByRole('button', { name: 'Later' }));

        request({ async: true, poll: true });
        expect(shown()).toBe(true);
        later();
        request({ async: true, poll: true });
        expect(shown()).toBe(false);

        request({ async: true });
        expect(shown()).toBe(true);
        later();

        vi.advanceTimersByTime(30 * 60 * 1000);
        request({ async: true, poll: true });
        expect(shown()).toBe(true);
    });
});
