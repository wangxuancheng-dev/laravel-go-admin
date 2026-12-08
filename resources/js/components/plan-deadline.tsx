import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { useFormatDateTime, useT } from '@/lib/i18n';

const dayMs = 24 * 60 * 60 * 1000;
/** Matches plan-ending reminders in commands/schedule.go (7d / 1d). */
const soonMs = 7 * dayMs;
const urgentMs = 1 * dayMs;

/** Shows plan/trial expiry: muted when far off, amber within 7 days, red within 1 day or ended. */
export function PlanDeadline({
    planExpiresAt,
    trialEndsAt,
}: {
    planExpiresAt?: string | null;
    trialEndsAt?: string | null;
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const deadline = planExpiresAt ?? trialEndsAt;
    if (!deadline) return null;

    const msLeft = new Date(deadline).getTime() - Date.now();
    const ended = msLeft <= 0;
    const urgent = ended || msLeft <= urgentMs;
    const soon = !urgent && msLeft <= soonMs;
    const date = formatDateTime(deadline);
    const isTrial = !planExpiresAt;
    const when = ended
        ? t('Ended {date}', { date })
        : isTrial
          ? t('Trial ends {date}', { date })
          : t('Expires {date}', { date });

    if (urgent || soon) {
        return (
            <Alert variant={urgent ? 'destructive' : 'warning'}>
                <AlertTitle>
                    {ended ? t('Plan ended') : isTrial ? t('Trial ending soon') : t('Plan ending soon')}
                </AlertTitle>
                <AlertDescription>{when}</AlertDescription>
            </Alert>
        );
    }

    return <p className="text-sm text-zinc-600 dark:text-zinc-400">{when}</p>;
}
