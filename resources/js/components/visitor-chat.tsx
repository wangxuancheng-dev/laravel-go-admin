import { Head } from '@inertiajs/react';
import { Headset, Search } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';

import { ChatReply } from '@/components/chat-reply';
import { ChatSearch } from '@/components/chat-search';
import { ChatEnded, ChatThread, type ChatJump, type ChatMessage, type Quoting } from '@/components/chat-thread';
import { Button } from '@/components/ui/button';
import { TypingListener, useChime, useSendTyping, useUnseen } from '@/lib/chat-alerts';
import { useT } from '@/lib/i18n';
import { pushed } from '@/lib/poll';
import { cn } from '@/lib/utils';

export type VisitorConversation = {
    id: number;
    status: string;
    rating: number | null;
    agent_read_at: string | null;
    queue_position: number;
    has_older: boolean;
    recall_minutes: number;
    edit_minutes: number;
    channel?: string;
    messages: ChatMessage[];
};

/** The frame a visitor chats in: who they're talking to and whether anyone is in, over `children`. */
export function ChatWindow({
    title,
    online,
    actions,
    className,
    children,
}: {
    title: string;
    /** Whether agents are within their hours. */
    online: boolean;
    actions?: ReactNode;
    className?: string;
    children: ReactNode;
}) {
    const t = useT();
    return (
        <div
            className={cn(
                'flex min-h-0 flex-col overflow-hidden border-zinc-200 bg-white dark:border-zinc-800 dark:bg-zinc-950',
                className,
            )}
        >
            <header className="flex items-center gap-3 border-b border-zinc-200 px-4 py-3 dark:border-zinc-800">
                <span className="flex size-9 shrink-0 items-center justify-center rounded-full bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900">
                    <Headset className="size-4" />
                </span>
                <div className="min-w-0 flex-1">
                    <p className="truncate text-sm font-semibold">{title}</p>
                    <p className="flex items-center gap-1.5 text-xs text-zinc-500 dark:text-zinc-400">
                        <span className={cn('size-1.5 rounded-full', online ? 'bg-emerald-500' : 'bg-zinc-400')} />
                        {online ? t('Online') : t('Away')}
                    </p>
                </div>
                {actions ? <div className="flex shrink-0 items-center gap-1">{actions}</div> : null}
            </header>
            {children}
        </div>
    );
}

/**
 * A visitor's chat in its window: the thread, their place in the queue, the agent typing, and a reply box, or the
 * rating once it ended. `path` is where its routes start (`/support`, `/admin/help`). Messages that arrive while the page
 * is in the background chime, count in the tab title and, in the widget's window, on the site's chat button.
 */
export function VisitorChat({
    conversation: c,
    path,
    title,
    online,
    actions,
    className,
    onNew,
}: {
    conversation: VisitorConversation;
    path: string;
    title: string;
    online: boolean;
    /** Shown in the header after the search button. */
    actions?: ReactNode;
    className?: string;
    onNew: () => void;
}) {
    const t = useT();
    const open = c.status === 'open';
    const [typing, setTyping] = useState(false);
    const [searching, setSearching] = useState(false);
    const [jump, setJump] = useState<ChatJump>();
    const [quote, setQuote] = useState<Quoting | null>(null);
    const ownMessageUrl = (m: ChatMessage) => (open && m.sender === 'visitor' ? `${path}/messages/${m.id}` : null);
    const sendTyping = useSendTyping(`${path}/typing`);
    const unseen = useUnseen(c.messages.findLast((m) => m.sender !== 'visitor')?.id);
    useChime(unseen);

    useEffect(() => {
        // The widget's button on the visitor's site shows the count; its script checks where this comes from.
        window.opener?.postMessage({ type: 'support-unread', count: unseen }, '*');
    }, [unseen]);

    return (
        <ChatWindow
            title={title}
            online={online}
            className={className}
            actions={
                <>
                    <Button
                        variant={searching ? 'outline' : 'ghost'}
                        size="icon"
                        className="size-8"
                        aria-label={t('Search this chat')}
                        onClick={() => setSearching(!searching)}
                    >
                        <Search className="size-4" />
                    </Button>
                    {actions}
                </>
            }
        >
            {unseen > 0 ? <Head title={`(${unseen}) ${title}`} /> : null}
            {searching ? (
                <div className="border-b border-zinc-200 px-4 py-3 dark:border-zinc-800">
                    <ChatSearch url={`${path}/messages`} onPick={(id) => setJump({ id })} />
                </div>
            ) : null}
            <ChatThread
                key={c.id}
                className="flex-1 bg-zinc-50/70 dark:bg-zinc-900/40"
                messages={c.messages}
                hasOlder={c.has_older}
                historyUrl={`${path}/messages`}
                mine="visitor"
                fileUrl={(id) => `${path}/files/${id}`}
                recallMinutes={c.recall_minutes}
                recallUrl={ownMessageUrl}
                editMinutes={c.edit_minutes}
                editUrl={ownMessageUrl}
                reactUrl={(m) => (open ? `${path}/messages/${m.id}/reactions` : null)}
                hideUrl={(m) => `${path}/messages/${m.id}/hides`}
                readAt={c.agent_read_at}
                typing={open && typing}
                jump={jump}
                onQuote={open ? setQuote : undefined}
            />
            {pushed && c.channel ? (
                <TypingListener channel={c.channel} visibility="public" id={c.id} from="agent" onTyping={setTyping} />
            ) : null}
            <footer className="space-y-2 border-t border-zinc-200 p-3 dark:border-zinc-800">
                {open && c.queue_position > 0 ? (
                    <p className="rounded-lg bg-zinc-100 px-3 py-2 text-center text-xs text-zinc-600 dark:bg-zinc-900 dark:text-zinc-300">
                        {c.queue_position === 1
                            ? t("You're next. An agent will be with you shortly.")
                            : t('{count} people are ahead of you.', { count: c.queue_position - 1 })}
                    </p>
                ) : null}
                {open ? (
                    <ChatReply
                        url={`${path}/messages`}
                        onTyping={sendTyping}
                        quote={quote}
                        onClearQuote={() => setQuote(null)}
                    />
                ) : (
                    <ChatEnded rateUrl={`${path}/rating`} rating={c.rating} onNew={onNew} />
                )}
            </footer>
        </ChatWindow>
    );
}
