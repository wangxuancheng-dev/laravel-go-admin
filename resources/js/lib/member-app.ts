import { router } from '@inertiajs/react';
import { useEffect, useSyncExternalStore } from 'react';

import { requestJSON } from '@/lib/http';
import type { AppStore } from '@/types';

// A workspace's own app is a shell around this site. It names itself, the push
// service it was built with, its store and its build at the end of its user agent.
const shell = typeof navigator === 'undefined' ? null : /MemberApp\/\d+ push\/(\w+)/.exec(navigator.userAgent);

/** Whether the page runs in a workspace's own app; false on the server. */
export function useMemberApp(): boolean {
    return useSyncExternalStore(
        () => () => {},
        () => shell !== null,
        () => false,
    );
}

const built =
    typeof navigator === 'undefined' ? null : /store\/(ios|google|china) build\/(\d+)/.exec(navigator.userAgent);
const release = shell && built ? { store: built[1] as AppStore, build: Number(built[2]) } : null;

/** The store and build of the workspace's own app the page runs in; null elsewhere and on the server. */
export function useAppRelease() {
    return useSyncExternalStore(
        () => () => {},
        () => release,
        () => null,
    );
}

/** What the shell's push plugins share: Capacitor's own (apns, fcm) and the shell's JPush one. */
type PushPlugin = {
    checkPermissions: () => Promise<{ receive: string }>;
    requestPermissions: () => Promise<{ receive: string }>;
    register: () => Promise<void>;
    addListener(event: 'registration', listener: (token: { value: string }) => void): unknown;
    addListener(
        event: 'pushNotificationActionPerformed',
        listener: (action: { notification: { data?: { path?: unknown } } }) => void,
    ): unknown;
};

let listening: PushPlugin | null = null;

function listen(): PushPlugin | null {
    const provider = shell?.[1];
    if (listening || !provider || provider === 'none') return listening;
    const { Capacitor } = window as { Capacitor?: { Plugins?: Record<string, PushPlugin | undefined> } };
    const push = Capacitor?.Plugins?.[provider === 'jpush' ? 'JPush' : 'PushNotifications'];
    if (!push) return null;
    listening = push;
    push.addListener('registration', ({ value }) => {
        // Refused when the workspace hasn't set push up; the app works without it.
        requestJSON('/members/device', {
            method: 'PUT',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ provider, token: value }),
        }).catch(() => {});
    });
    push.addListener('pushNotificationActionPerformed', ({ notification }) => {
        const path = notification.data?.path;
        if (typeof path === 'string' && /^\/(?!\/)/.test(path)) router.visit(path);
    });
    return push;
}

/** Opens tapped notifications, and registers the phone for the signed-in member's. */
export function useMemberPush(memberID: number | undefined) {
    useEffect(() => {
        const push = listen();
        if (!push || !memberID) return;
        void (async () => {
            let { receive } = await push.checkPermissions();
            if (receive.startsWith('prompt')) ({ receive } = await push.requestPermissions());
            if (receive === 'granted') await push.register();
        })().catch(() => {});
    }, [memberID]);
}
