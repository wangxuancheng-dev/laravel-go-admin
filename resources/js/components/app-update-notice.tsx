import { usePage } from '@inertiajs/react';
import { X } from 'lucide-react';
import { useState } from 'react';

import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';
import { useAppRelease } from '@/lib/member-app';
import type { SharedProps } from '@/types';

const dismissedKey = 'app-update-dismissed';

/** Asks members on an older build of the workspace's app to update; once dismissed, not again until the next build. */
export function AppUpdateNotice() {
    const t = useT();
    const release = useAppRelease();
    const { app_stores } = usePage<SharedProps>().props;
    const [dismissed, setDismissed] = useState(false);
    const store = release ? app_stores?.[release.store] : undefined;
    if (!release || !store || release.build >= store.build) return null;
    if (dismissed || Number(localStorage.getItem(dismissedKey)) >= store.build) return null;
    return (
        <div role="status" className="flex items-center gap-3 bg-primary px-4 py-2 text-sm text-primary-foreground">
            <span className="flex-1">{t('A new version of the app is available.')}</span>
            <Button asChild size="sm" variant="outline" className="text-foreground">
                <a href={store.url}>{t('Update')}</a>
            </Button>
            <button
                type="button"
                aria-label={t('Dismiss')}
                onClick={() => {
                    localStorage.setItem(dismissedKey, String(store.build));
                    setDismissed(true);
                }}
            >
                <X className="size-4" />
            </button>
        </div>
    );
}
