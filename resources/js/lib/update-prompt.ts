import { router } from '@inertiajs/react';

import { toast } from '@/lib/toast';

/** How long "Later" keeps polling from asking again. */
const SNOOZE_MS = 30 * 60 * 1000;

// Inertia sets poll on the visits usePoll makes, though its types leave it out.
let visit: { async: boolean; poll?: boolean } | undefined;
let snoozedUntil = 0;

export function snoozeUpdate() {
    snoozedUntil = Date.now() + SNOOZE_MS;
}

/**
 * Offers a refresh once a new release is out. Inertia loads the new version by
 * itself when a link is followed, but silently drops reloads and polls.
 */
export function promptForUpdates() {
    router.on('before', (event) => {
        visit = event.detail.visit;
    });
    router.on('location', (event) => {
        if (!event.detail.versionChange || !visit?.async) return;
        // Someone who refreshes by hand gets an answer even after "Later".
        if (visit.poll && Date.now() < snoozedUntil) return;
        toast.update('A new version is available. Refresh to keep using the system.');
    });
}
