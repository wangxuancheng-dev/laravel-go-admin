import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { formatRelative, useFormatDateTime, useLocale, useT } from '@/lib/i18n';

/** One signed-in browser of a user (`actions.DeviceSession`). */
export type DeviceSession = {
    id: number;
    browser: string;
    os: string;
    ip_address: string;
    signed_in_at: string;
    last_active_at: string;
    current: boolean;
};

export function useDeviceName() {
    const t = useT();
    return (session: DeviceSession) => {
        if (session.browser && session.os) return t('{browser} on {os}', { browser: session.browser, os: session.os });
        return session.browser || session.os || t('Unknown browser');
    };
}

export function SessionList({
    sessions,
    busy,
    onSignOut,
}: {
    sessions: DeviceSession[];
    busy: boolean;
    onSignOut: (session: DeviceSession) => void;
}) {
    const t = useT();
    const locale = useLocale();
    const formatDateTime = useFormatDateTime();
    const deviceName = useDeviceName();

    if (sessions.length === 0) {
        return <p className="text-sm text-zinc-500 dark:text-zinc-400">{t('No signed-in browsers.')}</p>;
    }
    return (
        <ul className="divide-y divide-zinc-200 text-sm dark:divide-zinc-800">
            {sessions.map((session) => (
                <li
                    key={session.id}
                    className="flex flex-col gap-2 py-3 first:pt-0 last:pb-0 sm:flex-row sm:items-center sm:justify-between"
                >
                    <div className="min-w-0 space-y-1">
                        <div className="flex flex-wrap items-center gap-2 font-medium">
                            {deviceName(session)}
                            {session.current && <Badge variant="success">{t('This browser')}</Badge>}
                        </div>
                        <div className="text-xs text-zinc-500 dark:text-zinc-400">
                            {[
                                session.ip_address,
                                `${t('Last active')} ${formatRelative(locale, session.last_active_at, Date.now())}`,
                                t('Signed in {time}', { time: formatDateTime(session.signed_in_at) }),
                            ]
                                .filter(Boolean)
                                .join(' · ')}
                        </div>
                    </div>
                    {!session.current && (
                        <Button
                            size="sm"
                            variant="outline"
                            className="w-fit shrink-0"
                            disabled={busy}
                            onClick={() => onSignOut(session)}
                        >
                            {t('Sign out')}
                        </Button>
                    )}
                </li>
            ))}
        </ul>
    );
}
