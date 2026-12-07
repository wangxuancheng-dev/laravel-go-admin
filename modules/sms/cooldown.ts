import { useEffect, useState } from 'react';

import type { AltchaChallenge } from '@/lib/altcha';

/** The captcha props the server sends a section that asks for a code (captcha.PageProps). */
export type CaptchaProps = {
    captcha_enabled?: boolean;
    captcha_driver?: string;
    captcha_site_key?: string;
    captcha_challenge?: AltchaChallenge;
};

/** Seconds left before another code may be asked for, matching the server's one a minute. */
export function useCooldown(seconds = 60): [number, () => void] {
    const [left, setLeft] = useState(0);

    useEffect(() => {
        if (left <= 0) return;
        const timer = window.setTimeout(() => setLeft(left - 1), 1000);
        return () => window.clearTimeout(timer);
    }, [left]);

    return [left, () => setLeft(seconds)];
}
