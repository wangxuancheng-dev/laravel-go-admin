import { router, usePage } from '@inertiajs/react';
import { useMemo } from 'react';

import { applyBrandColor } from '@/lib/brand';
import { requestJSON } from '@/lib/http';
import { getLocale, setLocale, type Locale } from '@/lib/i18n';
import { setTheme, type Theme } from '@/lib/theme';
import { setTimezone, type Timezone } from '@/lib/timezone';
import type { SharedProps } from '@/types';

/** What the server keeps for the signed-in user; '' is not chosen. */
export type Preferences = { theme: string; accent: string; timezone: string };

type Patch = {
    locale?: Locale;
    theme?: Theme;
    /** A brand colour id or 'neutral'; null follows the workspace. */
    accent?: string | null;
    timezone?: Timezone;
};

/**
 * The header's appearance choices. Each applies at once in this browser and,
 * for a signed-in user, is saved so it follows them to another device. Outside
 * the consoles (login, visitors' pages) it only changes this browser.
 */
export function usePreferences() {
    const { props } = usePage<SharedProps>();
    const signedIn = Boolean(props.auth?.user);
    const base = props.base;
    const workspaceColor = props.brand_color ?? '';

    return useMemo(() => {
        async function save(patch: Patch) {
            if (!signedIn) return;
            try {
                await requestJSON(`${base}/profile/preferences`, {
                    method: 'PUT',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(patch),
                });
            } catch {
                // The choice still holds in this browser; saving is best-effort.
            }
        }

        return {
            chooseTheme: (theme: Theme) => {
                setTheme(theme);
                void save({ theme });
            },
            chooseTimezone: (timezone: Timezone) => {
                setTimezone(timezone);
                void save({ timezone });
            },
            chooseAccent: (accent: string | null) => {
                applyBrandColor(accent === null ? workspaceColor : accent);
                void save({ accent });
            },
            /**
             * Switches the UI language, then reloads the page's props so copy
             * the server wrote (notifications, flash) follows. The server
             * reads a signed-in user's saved language, so it saves first.
             */
            switchLocale: async (locale: Locale) => {
                if (locale === getLocale()) return;
                await setLocale(locale);
                await save({ locale });
                router.reload();
            },
        };
    }, [signedIn, base, workspaceColor]);
}
