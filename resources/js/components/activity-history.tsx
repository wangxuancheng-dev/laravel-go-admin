import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Skeleton } from '@/components/ui/skeleton';
import { useFormatDateTime, useT } from '@/lib/i18n';

/** One operation on a record; the server's `oplog.Entry`. */
export type HistoryEntry = {
    id: number;
    method: string;
    /** Path below the record's own, such as `/disable`; '' is the record itself. */
    action: string;
    actor: { id: number; name: string; email: string } | null;
    input?: Record<string, unknown>;
    before?: Record<string, unknown>;
    after?: Record<string, unknown>;
    created_at: string;
};

/**
 * What each operation reads as, keyed by `METHOD action` with numeric path
 * segments written `{id}` (e.g. `DELETE /invites/{id}`). null leaves an
 * operation out, for checks that change nothing.
 */
export type HistoryLabels = Record<string, string | null>;

/** Form fields that say nothing about the change. */
const NOISE = new Set(['_token', '_method', 'password', 'password_confirmation']);
const MAX_VALUE = 80;

export function historyKey(entry: Pick<HistoryEntry, 'method' | 'action'>) {
    return `${entry.method} ${entry.action.replace(/\/\d+(?=\/|$)/g, '/{id}')}`;
}

/** A record's change timeline: who did what, when, and with which values. */
export function ActivityHistory({ entries, labels }: { entries: HistoryEntry[] | undefined; labels: HistoryLabels }) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const shown = entries?.filter((entry) => labels[historyKey(entry)] !== null);

    return (
        <Card>
            <CardHeader>
                <CardTitle>{t('Change history')}</CardTitle>
            </CardHeader>
            <CardContent>
                {shown === undefined ? (
                    <div className="space-y-3">
                        <Skeleton className="h-10 w-full" />
                        <Skeleton className="h-10 w-full" />
                    </div>
                ) : shown.length === 0 ? (
                    <p className="text-sm text-zinc-500 dark:text-zinc-400">{t('No changes recorded yet.')}</p>
                ) : (
                    <ol className="relative space-y-4 border-l border-zinc-200 pl-4 dark:border-zinc-800">
                        {shown.map((entry) => {
                            const label = labels[historyKey(entry)];
                            const details = detailsOf(entry);
                            return (
                                <li key={entry.id} className="relative">
                                    <span
                                        aria-hidden
                                        className="absolute top-1.5 -left-[1.3rem] size-2 rounded-full bg-primary ring-4 ring-white dark:ring-zinc-950"
                                    />
                                    <div className="flex flex-wrap items-baseline gap-x-2 text-sm">
                                        <span className="font-medium">
                                            {label ? t(label) : `${entry.method} ${entry.action || '/'}`}
                                        </span>
                                        <span className="text-zinc-500 dark:text-zinc-400">
                                            {entry.actor
                                                ? t('by {name}', { name: entry.actor.name || entry.actor.email })
                                                : t('by a deleted user')}
                                        </span>
                                        <time
                                            dateTime={entry.created_at}
                                            className="ml-auto text-xs text-zinc-500 tabular-nums dark:text-zinc-400"
                                        >
                                            {formatDateTime(entry.created_at)}
                                        </time>
                                    </div>
                                    {details.length > 0 ? (
                                        <dl className="mt-1 grid grid-cols-[minmax(6rem,auto)_1fr] gap-x-3 gap-y-0.5 text-xs">
                                            {details.map(([field, value]) => (
                                                <div key={field} className="contents">
                                                    <dt className="font-mono text-zinc-500 dark:text-zinc-400">
                                                        {field}
                                                    </dt>
                                                    <dd className="min-w-0 break-words text-zinc-700 dark:text-zinc-300">
                                                        {value}
                                                    </dd>
                                                </div>
                                            ))}
                                        </dl>
                                    ) : null}
                                </li>
                            );
                        })}
                    </ol>
                )}
            </CardContent>
        </Card>
    );
}

/**
 * The fields to show under an entry: before → after where the server recorded
 * a diff, otherwise the values the form sent.
 */
export function detailsOf(entry: HistoryEntry): [string, string][] {
    if (entry.before || entry.after) {
        const before = entry.before ?? {};
        const after = entry.after ?? {};
        return [...new Set([...Object.keys(before), ...Object.keys(after)])]
            .filter((key) => !NOISE.has(key) && format(before[key]) !== format(after[key]))
            .map((key) => [key, `${format(before[key])} → ${format(after[key])}`]);
    }
    return Object.entries(entry.input ?? {})
        .filter(([key]) => !NOISE.has(key))
        .map(([key, value]) => [key, format(value)]);
}

function format(value: unknown): string {
    if (value === null || value === undefined || value === '') return '—';
    if (Array.isArray(value)) {
        if (value.length === 0) return '—';
        if (value.every((item) => typeof item === 'string' || typeof item === 'number')) value = value.join(', ');
    }
    const text = typeof value === 'string' ? value : JSON.stringify(value);
    return text.length > MAX_VALUE ? `${text.slice(0, MAX_VALUE)}…` : text;
}
