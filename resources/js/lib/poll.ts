import { usePoll } from '@inertiajs/react';
import { useEffect } from 'react';

/** Whether Reverb pushes live props, so polling only needs to keep presence fresh. */
export const pushed =
    typeof import.meta.env.VITE_REVERB_APP_KEY === 'string' && import.meta.env.VITE_REVERB_APP_KEY !== '';

/** How often a chat page polls: with push, only to show its reader as online. */
export const chatPollInterval = pushed ? 20_000 : 3000;

/** Reloads the `only` props every few seconds while active, such as while a queued job is unfinished. */
export function usePollWhile(active: boolean, only: string[], interval = 3000) {
    const { start, stop } = usePoll(interval, { only }, { autoStart: false });
    useEffect(() => {
        if (!active) return;
        start();
        return stop;
    }, [active, start, stop]);
}
