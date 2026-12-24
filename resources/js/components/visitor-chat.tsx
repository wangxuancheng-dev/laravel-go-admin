import { Head } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import { Search } from 'lucide-react';

import { ChatSearch } from '@/components/chat-search';
import { ChatEnded, ChatReply, ChatThread, type ChatJump, type ChatMessage } from '@/components/chat-thread';
import { Button } from '@/components/ui/button';
import { TypingListener, useChime, useSendTyping, useUnseen } from '@/lib/chat-alerts';
import { useT } from '@/lib/i18n';
import { pushed } from '@/lib/poll';

export type VisitorConversation = {
    id: number;
    status: string;
    rating: number | null;
    agent_read_at: string | null;
    queue_position: number;
    has_older: boolean;
    channel?: string;
    messages: ChatMessage[];
};

/**
 * A visitor's chat: the thread, their place in the queue, the agent typing, and a reply box, or the rating once
 * it ended. `path` is where its routes start (`/support`, `/help`). Messages that arrive while the page is in the
 * background chime, count in the tab title and, in the widget's window, on the site's chat button.
 */
export function VisitorChat({
    conversation: c,
    path,
    title,
    onNew,
}: {
    conversation: VisitorConversation;
    path: string;
    title: string;
    onNew: () => void;
}) {
    const t = useT();
    const open = c.status === 'open';
    const [typing, setTyping] = useState(false);
    const [searching, setSearching] = useState(false);
    const [jump, setJump] = useState<ChatJump>();
    const sendTyping = useSendTyping(`${path}/typing`);
    const unseen = useUnseen(c.messages.findLast((m) => m.sender !== 'visitor')?.id);
    useChime(unseen);

    useEffect(() => {
        // The widget's button on the visitor's site shows the count; its script checks where this comes from.
        window.opener?.postMessage({ type: 'support-unread', count: unseen }, '*');
    }, [unseen]);

    return (
        <div className="flex flex-col gap-4">
            {unseen > 0 ? <Head title={`(${unseen}) ${title}`} /> : null}
            <div className="flex justify-end">
                <Button
                    variant={searching ? 'outline' : 'ghost'}
                    size="icon"
                    aria-label={t('Search this chat')}
                    onClick={() => setSearching(!searching)}
                >
                    <Search className="size-4" />
                </Button>
            </div>
            {searching ? <ChatSearch url={`${path}/messages`} onPick={(id) => setJump({ id })} /> : null}
            <ChatThread
                key={c.id}
                className="h-[60vh] min-h-80"
                messages={c.messages}
                hasOlder={c.has_older}
                historyUrl={`${path}/messages`}
                mine="visitor"
                fileUrl={(id) => `${path}/files/${id}`}
                readAt={c.agent_read_at}
                jump={jump}
                typing={open && typing}
            />
            {pushed && c.channel ? (
                <TypingListener channel={c.channel} visibility="public" id={c.id} from="agent" onTyping={setTyping} />
            ) : null}
            {open && c.queue_position > 0 ? (
                <p className="text-center text-sm text-zinc-500 dark:text-zinc-400">
                    {c.queue_position === 1
                        ? t("You're next. An agent will be with you shortly.")
                        : t('{count} people are ahead of you.', { count: c.queue_position - 1 })}
                </p>
            ) : null}
            {open ? (
                <ChatReply url={`${path}/messages`} onTyping={sendTyping} />
            ) : (
                <ChatEnded rateUrl={`${path}/rating`} rating={c.rating} onNew={onNew} />
            )}
        </div>
    );
}
