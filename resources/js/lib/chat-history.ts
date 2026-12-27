import { useCallback, useRef, useState } from 'react';

import type { ChatMessage } from '@/components/chat-thread';
import { requestJSON } from '@/lib/http';
import { intlOf, useLocale, useT } from '@/lib/i18n';
import { useTimezone } from '@/lib/timezone';

type Page = { messages: ChatMessage[]; has_older: boolean };

/** a and b as one list by id, oldest first, b's copy of a message winning (it may have gained a translation). */
function merge(a: ChatMessage[], b: ChatMessage[]): ChatMessage[] {
    const byId = new Map(a.map((m) => [m.id, m]));
    for (const m of b) byId.set(m.id, m);
    return [...byId.values()].sort((x, y) => x.id - y.id);
}

/**
 * Every message of a chat the page has seen: the latest page the server sends (`messages`, refreshed as the chat
 * goes on), plus earlier pages fetched from `url` as the reader scrolls back. Messages the latest page no longer
 * holds stay, so a long-open chat never loses its middle.
 */
export function useChatHistory(messages: ChatMessage[], hasOlder: boolean, url: string) {
    const [all, setAll] = useState(messages);
    const [given, setGiven] = useState(messages);
    const [more, setMore] = useState(hasOlder);
    const [loading, setLoading] = useState(false);
    // Earlier pages stay in all, so what the reader hid is left out here rather than by the server alone.
    const [hidden, setHidden] = useState<number[]>([]);
    const busy = useRef(false);
    if (messages !== given) {
        setGiven(messages);
        setAll(merge(all, messages));
    }

    /** The page before message `before`; `beforeShow` runs just before it is added. */
    async function fetchBefore(before: number, beforeShow?: () => void) {
        const page = await requestJSON<Page>(`${url}?before=${before}`);
        beforeShow?.();
        setAll((current) => merge(page?.messages ?? [], current));
        setMore(page?.has_older ?? false);
        return page;
    }

    async function guarded(work: () => Promise<unknown>) {
        if (busy.current) return;
        busy.current = true;
        setLoading(true);
        try {
            await work();
        } finally {
            busy.current = false;
            setLoading(false);
        }
    }

    /** Fetches the page before the earliest message. */
    function loadOlder(beforeShow?: () => void) {
        if (more && all.length > 0) void guarded(() => fetchBefore(all[0].id, beforeShow));
    }

    /** Fetches earlier pages until message `id` is among them. */
    function loadUntil(id: number) {
        return guarded(async () => {
            let first = all[0]?.id ?? 0;
            let older = more;
            while (first > id && older) {
                const page = await fetchBefore(first);
                first = page?.messages[0]?.id ?? 0;
                older = page?.has_older ?? false;
            }
        });
    }

    return {
        all: all.filter((m) => !hidden.includes(m.id)),
        more,
        loading,
        loadOlder,
        loadUntil,
        drop: (id: number) => setHidden((ids) => [...ids, id]),
    };
}

/** A message's day on the reader's clock, and how to name it: "Today", "Yesterday", or the date. */
export function useChatDays() {
    const t = useT();
    const locale = useLocale();
    const timeZone = useTimezone();
    const dayOf = useCallback((value: string) => new Date(value).toLocaleDateString('en-CA', { timeZone }), [timeZone]);
    const label = useCallback(
        (value: string) => {
            const day = dayOf(value);
            if (day === dayOf(new Date().toISOString())) return t('Today');
            if (day === dayOf(new Date(Date.now() - 86_400_000).toISOString())) return t('Yesterday');
            return new Date(value).toLocaleDateString(intlOf(locale), {
                timeZone,
                year: 'numeric',
                month: 'long',
                day: 'numeric',
            });
        },
        [dayOf, locale, t, timeZone],
    );
    const time = useCallback(
        (value: string) =>
            new Date(value).toLocaleTimeString(intlOf(locale), {
                timeZone,
                hour: '2-digit',
                minute: '2-digit',
                hourCycle: 'h23',
            }),
        [locale, timeZone],
    );
    return { dayOf, label, time };
}
