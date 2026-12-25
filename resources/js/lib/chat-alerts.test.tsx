import { act, renderHook } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vite-plus/test';

import { useSoundBlocked } from '@/lib/chat-alerts';

vi.mock('@laravel/echo-react', () => ({ useEcho: vi.fn(), useEchoPublic: vi.fn() }));

// Like a browser before the first click: suspended, and resume() waits until a gesture allows it.
class HeldAudio extends EventTarget {
    state = 'suspended';
    allowed = false;
    resume() {
        if (!this.allowed) return new Promise<void>(() => undefined);
        this.state = 'running';
        this.dispatchEvent(new Event('statechange'));
        return Promise.resolve();
    }
}

describe('useSoundBlocked', () => {
    afterEach(() => vi.unstubAllGlobals());

    it('says sound is held back until the reader clicks', async () => {
        let audio: HeldAudio | undefined;
        vi.stubGlobal(
            'AudioContext',
            vi.fn(function () {
                audio = new HeldAudio();
                return audio;
            }),
        );
        const { result } = renderHook(() => useSoundBlocked(true));
        expect(result.current).toBe(true);

        audio!.allowed = true;
        await act(async () => {
            window.dispatchEvent(new Event('pointerdown'));
        });
        expect(result.current).toBe(false);
    });

    it('says nothing while sound is off', () => {
        const { result } = renderHook(() => useSoundBlocked(false));
        expect(result.current).toBe(false);
    });
});
