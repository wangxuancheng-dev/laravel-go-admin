import { useEffect, useState } from 'react';

/** Seconds left before another text code may be asked for, matching the server's one a minute. */
export function useCooldown(seconds = 60): [number, () => void] {
    const [left, setLeft] = useState(0);

    useEffect(() => {
        if (left <= 0) return;
        const timer = window.setTimeout(() => setLeft(left - 1), 1000);
        return () => window.clearTimeout(timer);
    }, [left]);

    return [left, () => setLeft(seconds)];
}
