import { forwardRef, useEffect, useImperativeHandle, useRef } from 'react';

import { type AltchaChallenge, solveAltcha } from '@/lib/altcha';

export type CaptchaWidgetHandle = {
    token: () => Promise<string>;
    reset: () => void;
};

type Props = {
    driver?: string;
    siteKey?: string;
    challenge?: AltchaChallenge;
};

type CaptchaApi = {
    render: (el: HTMLElement, opts: { sitekey: string; callback?: (token: string) => void }) => string;
    reset: (widgetId?: string) => void;
    remove?: (widgetId?: string) => void;
    getResponse: (widgetId?: string) => string;
};

declare global {
    interface Window {
        turnstile?: CaptchaApi;
        hcaptcha?: CaptchaApi;
    }
}

function scriptSrc(driver?: string): string {
    return driver === 'hcaptcha'
        ? 'https://js.hcaptcha.com/1/api.js?render=explicit'
        : 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';
}

function apiReady(driver?: string): CaptchaApi | undefined {
    return driver === 'hcaptcha' ? window.hcaptcha : window.turnstile;
}

function loadCaptchaScript(driver?: string): Promise<void> {
    const src = scriptSrc(driver);
    const base = src.split('?')[0];
    if (apiReady(driver)) return Promise.resolve();

    const existing = document.querySelector<HTMLScriptElement>(`script[src^="${base}"]`);
    if (existing) {
        return new Promise((resolve, reject) => {
            if (apiReady(driver)) {
                resolve();
                return;
            }
            existing.addEventListener('load', () => resolve(), { once: true });
            existing.addEventListener('error', () => reject(new Error('Captcha script failed to load.')), {
                once: true,
            });
        });
    }

    return new Promise((resolve, reject) => {
        const script = document.createElement('script');
        script.src = src;
        script.async = true;
        script.onload = () => resolve();
        script.onerror = () => reject(new Error('Captcha script failed to load.'));
        document.body.appendChild(script);
    });
}

/** The configured captcha; renders nothing when the page has none. */
export const CaptchaWidget = forwardRef<CaptchaWidgetHandle, Props>(function CaptchaWidget(
    { driver, siteKey, challenge },
    ref,
) {
    if (driver === 'altcha') {
        return challenge ? <AltchaWidget ref={ref} challenge={challenge} /> : null;
    }
    return siteKey ? <HostedWidget ref={ref} driver={driver} siteKey={siteKey} /> : null;
});

/**
 * Solves the page's ALTCHA challenge in the background as soon as it loads, so
 * nobody has to read or click anything. Each render of the page brings a new
 * challenge, which also replaces one spent on a failed submit.
 */
const AltchaWidget = forwardRef<CaptchaWidgetHandle, { challenge: AltchaChallenge }>(function AltchaWidget(
    { challenge },
    ref,
) {
    const solution = useRef<Promise<string>>(Promise.resolve(''));

    useImperativeHandle(ref, () => ({
        token: () => solution.current.catch(() => ''),
        reset: () => {},
    }));

    useEffect(() => {
        const abort = new AbortController();
        solution.current = solveAltcha(challenge, abort.signal);
        solution.current.catch(() => {});
        return () => abort.abort();
    }, [challenge]);

    return null;
});

/** Explicit Turnstile/hCaptcha widget that re-renders on Inertia visits. */
const HostedWidget = forwardRef<CaptchaWidgetHandle, { driver?: string; siteKey: string }>(function HostedWidget(
    { driver, siteKey },
    ref,
) {
    const containerRef = useRef<HTMLDivElement>(null);
    const widgetIdRef = useRef<string | null>(null);
    const tokenRef = useRef('');

    useImperativeHandle(ref, () => ({
        token: async () => {
            const id = widgetIdRef.current;
            const api = apiReady(driver);
            if (id != null && api) {
                return api.getResponse(id) || tokenRef.current;
            }
            return tokenRef.current;
        },
        reset: () => {
            tokenRef.current = '';
            const id = widgetIdRef.current;
            const api = apiReady(driver);
            if (id != null && api) api.reset(id);
        },
    }));

    useEffect(() => {
        let cancelled = false;
        const el = containerRef.current;
        if (!el || !siteKey) return;

        loadCaptchaScript(driver)
            .then(() => {
                if (cancelled || !containerRef.current) return;
                const api = apiReady(driver);
                if (!api) return;
                containerRef.current.innerHTML = '';
                widgetIdRef.current = api.render(containerRef.current, {
                    sitekey: siteKey,
                    callback: (token) => {
                        tokenRef.current = token;
                    },
                });
            })
            .catch(() => {
                // Submit will fail verification if the widget never loads.
            });

        return () => {
            cancelled = true;
            tokenRef.current = '';
            const id = widgetIdRef.current;
            widgetIdRef.current = null;
            const api = apiReady(driver);
            if (id != null && api?.remove) {
                try {
                    api.remove(id);
                } catch {
                    // Already torn down by navigation.
                }
            }
            if (el) el.innerHTML = '';
        };
    }, [driver, siteKey]);

    return <div ref={containerRef} />;
});
