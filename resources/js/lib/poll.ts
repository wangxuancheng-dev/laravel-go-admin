import { usePoll } from '@inertiajs/react';
import { useEffect } from 'react';

/** Reloads the `only` props every few seconds while active, such as while a queued job is unfinished. */
export function usePollWhile(active: boolean, only: string[], interval = 3000) {
    const { start, stop } = usePoll(interval, { only }, { autoStart: false });
    useEffect(() => {
        if (!active) return;
        start();
        return stop;
    }, [active, start, stop]);
}
