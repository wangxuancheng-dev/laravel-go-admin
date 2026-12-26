import { useSyncExternalStore } from 'react';

type InstallPrompt = Event & { prompt: () => Promise<unknown> };
/** How this browser installs the site: by its own prompt, or by hand on iOS, which has none. */
type InstallMethod = 'prompt' | 'manual' | null;

let prompt: InstallPrompt | null = null;
const listeners = new Set<() => void>();

function setPrompt(next: InstallPrompt | null) {
    prompt = next;
    listeners.forEach((listener) => listener());
}

// The browser offers once per page load, maybe before a page with the button
// is open, so site-shell.tsx loads this on every visitors' page.
if (typeof window !== 'undefined') {
    window.addEventListener('beforeinstallprompt', (event) => setPrompt(event as InstallPrompt));
    window.addEventListener('appinstalled', () => setPrompt(null));
}

function installMethod(): InstallMethod {
    if (prompt) return 'prompt';
    const { userAgent, maxTouchPoints } = navigator;
    // iPads call themselves Macs. Browsers inside apps such as WeChat leave out "Safari/" and can't install.
    const ios = /iPhone|iPad/.test(userAgent) || (userAgent.includes('Macintosh') && maxTouchPoints > 1);
    const installed = window.matchMedia?.('(display-mode: standalone)').matches;
    return ios && userAgent.includes('Safari/') && !installed ? 'manual' : null;
}

function subscribe(listener: () => void) {
    listeners.add(listener);
    return () => listeners.delete(listener);
}

export function useInstallMethod(): InstallMethod {
    return useSyncExternalStore(subscribe, installMethod, () => null);
}

/** Opens the browser's prompt, which each offer allows once. */
export function promptInstall() {
    void prompt?.prompt();
    setPrompt(null);
}
