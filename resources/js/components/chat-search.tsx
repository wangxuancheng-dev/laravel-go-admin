import { Search } from 'lucide-react';
import { useEffect, useState } from 'react';

import type { ChatMessage } from '@/components/chat-thread';
import { Input } from '@/components/ui/input';
import { useChatDays } from '@/lib/chat-history';
import { requestJSON } from '@/lib/http';
import { useT } from '@/lib/i18n';
import { FILTER_DEBOUNCE_MS } from '@/lib/list-query';

/** Finds what was said in one chat, in the original or its translation; picking a match jumps the thread to it. */
export function ChatSearch({ url, onPick }: { url: string; onPick: (id: number) => void }) {
    const t = useT();
    const days = useChatDays();
    const [q, setQ] = useState('');
    const [found, setFound] = useState<{ q: string; messages: ChatMessage[] } | null>(null);
    const term = q.trim();

    useEffect(() => {
        if (term === '') return;
        const timer = setTimeout(async () => {
            const page = await requestJSON<{ messages: ChatMessage[] }>(`${url}?q=${encodeURIComponent(term)}`);
            setFound({ q: term, messages: (page?.messages ?? []).reverse() });
        }, FILTER_DEBOUNCE_MS);
        return () => clearTimeout(timer);
    }, [term, url]);

    return (
        <div className="space-y-2">
            <div className="relative">
                <Search className="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-zinc-400" />
                <Input
                    autoFocus
                    className="pl-8"
                    placeholder={t('Search this chat')}
                    aria-label={t('Search this chat')}
                    maxLength={100}
                    value={q}
                    onChange={(e) => setQ(e.target.value)}
                />
            </div>
            {term !== '' && found?.q === term ? (
                found.messages.length === 0 ? (
                    <p className="text-sm text-zinc-500 dark:text-zinc-400">{t('No matches.')}</p>
                ) : (
                    <ul className="max-h-48 divide-y divide-zinc-100 overflow-y-auto rounded-md border border-zinc-200 dark:divide-zinc-800 dark:border-zinc-800">
                        {found.messages.map((m) => (
                            <li key={m.id}>
                                <button
                                    type="button"
                                    className="flex w-full items-baseline gap-3 px-3 py-2 text-left text-sm hover:bg-zinc-50 dark:hover:bg-zinc-900"
                                    onClick={() => onPick(m.id)}
                                >
                                    <span className="shrink-0 text-xs text-zinc-500 dark:text-zinc-400">
                                        {days.label(m.created_at)} {days.time(m.created_at)}
                                    </span>
                                    <span className="truncate">{m.translation || m.body}</span>
                                </button>
                            </li>
                        ))}
                    </ul>
                )
            ) : null}
        </div>
    );
}
