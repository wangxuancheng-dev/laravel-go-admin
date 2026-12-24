import { Link, router } from '@inertiajs/react';
import { MessageSquareText } from 'lucide-react';
import { useState } from 'react';

import { ChatReply, ChatThread, type ChatMessage, type QuickReply } from '@/components/chat-thread';
import { EmptyState } from '@/components/empty-state';
import { SelectField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { chatPollInterval, usePollWhile } from '@/lib/poll';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { cn, useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

import { QuickRepliesDialog } from './QuickRepliesDialog';

type Conversation = {
    id: number;
    visitor_name: string;
    visitor_email: string;
    visitor_language: string;
    agent_id: number | null;
    status: string;
    last_message_at: string | null;
    agent?: { id: number; name: string };
    tenant?: { id: number; name: string };
    requester_id: number | null;
};

type Agent = { id: number; name: string; online: boolean };

type Props = {
    conversations: Conversation[];
    conversation: (Conversation & { messages: ChatMessage[] }) | null;
    agents: Agent[];
    me: number;
    quick_replies: QuickReply[];
};

export default function SupportIndex({ conversations, conversation, agents, me, quick_replies }: Props) {
    const t = useT();
    const [managing, setManaging] = useState(false);
    usePollWhile(true, ['conversations', 'conversation', 'agents'], chatPollInterval);

    return (
        <Page
            title={t('Support')}
            actions={
                <Button variant="outline" onClick={() => setManaging(true)}>
                    <MessageSquareText className="size-4" />
                    {t('Quick replies')}
                </Button>
            }
        >
            <QuickRepliesDialog replies={quick_replies} open={managing} onOpenChange={setManaging} />
            <div className="grid gap-4 lg:grid-cols-[20rem_1fr]">
                <Card>
                    <CardContent className="p-0">
                        {conversations.length === 0 ? (
                            <EmptyState title={t('No open chats.')} />
                        ) : (
                            <ul className="divide-y divide-zinc-200 dark:divide-zinc-800">
                                {conversations.map((c) => (
                                    <ConversationRow
                                        key={c.id}
                                        conversation={c}
                                        me={me}
                                        active={c.id === conversation?.id}
                                    />
                                ))}
                            </ul>
                        )}
                    </CardContent>
                </Card>
                {conversation ? (
                    <ChatPanel conversation={conversation} agents={agents} me={me} quickReplies={quick_replies} />
                ) : (
                    <Card>
                        <CardContent>
                            <EmptyState title={t('Choose a chat.')} />
                        </CardContent>
                    </Card>
                )}
            </div>
        </Page>
    );
}

function ConversationRow({ conversation: c, me, active }: { conversation: Conversation; me: number; active: boolean }) {
    const t = useT();
    const base = useBase();
    const formatDateTime = useFormatDateTime();
    return (
        <li>
            <Link
                href={`${base}/support/chats/${c.id}`}
                preserveScroll
                className={cn(
                    'block px-4 py-3 text-sm hover:bg-zinc-50 dark:hover:bg-zinc-900',
                    active && 'bg-zinc-100 dark:bg-zinc-800',
                )}
            >
                <div className="flex items-center justify-between gap-2">
                    <span className="truncate font-medium">{c.visitor_name}</span>
                    {c.agent_id === null ? (
                        <Badge>{t('Waiting')}</Badge>
                    ) : c.agent_id === me ? (
                        <Badge variant="success">{t('Mine')}</Badge>
                    ) : (
                        <Badge variant="secondary">{c.agent?.name}</Badge>
                    )}
                </div>
                <div className="mt-1 text-xs text-zinc-500 dark:text-zinc-400">
                    {[
                        c.tenant?.name,
                        member(c) ? t('Member') : '',
                        c.visitor_language,
                        c.last_message_at ? formatDateTime(c.last_message_at) : '',
                    ]
                        .filter(Boolean)
                        .join(' · ')}
                </div>
            </Link>
        </li>
    );
}

function ChatPanel({
    conversation: c,
    agents,
    me,
    quickReplies,
}: {
    conversation: Props['conversation'] & {};
    agents: Agent[];
    me: number;
    quickReplies: QuickReply[];
}) {
    const t = useT();
    const base = useBase();
    const { busy, run, confirmThen } = useVisitLock();
    const open = c.status === 'open';
    const mine = c.agent_id === me;

    function handOver(agentId: string) {
        run((opts) =>
            router.put(
                `${base}/support/chats/${c.id}/agent`,
                { agent_id: Number(agentId) },
                { ...opts, preserveScroll: true },
            ),
        );
    }

    async function end() {
        await confirmThen({ title: t('End this chat?'), confirmLabel: t('End chat'), destructive: true }, (opts) =>
            router.delete(`${base}/support/chats/${c.id}`, opts),
        );
    }

    return (
        <Card className="flex min-h-[32rem] flex-col">
            <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2">
                <div>
                    <CardTitle>{c.visitor_name}</CardTitle>
                    <p className="text-sm text-zinc-500 dark:text-zinc-400">
                        {[
                            c.tenant ? t('Tenant: {name}', { name: c.tenant.name }) : '',
                            c.visitor_email,
                            c.visitor_language,
                        ]
                            .filter(Boolean)
                            .join(' · ')}
                    </p>
                </div>
                {open ? (
                    <div className="flex items-end gap-2">
                        <div className="w-48">
                            <SelectField
                                id="support_agent"
                                label={t('Agent')}
                                value={c.agent_id ? String(c.agent_id) : ''}
                                placeholder={t('Waiting')}
                                disabled={busy}
                                onChange={handOver}
                                options={[
                                    ...agents.map((a) => ({
                                        value: String(a.id),
                                        label: a.online ? a.name : t('{name} (offline)', { name: a.name }),
                                    })),
                                    // Someone overseeing the desk may hold a chat without being an agent.
                                    ...(c.agent && !agents.some((a) => a.id === c.agent_id)
                                        ? [{ value: String(c.agent.id), label: c.agent.name }]
                                        : []),
                                ]}
                            />
                        </div>
                        <Button variant="outline" disabled={busy} onClick={end}>
                            {t('End chat')}
                        </Button>
                    </div>
                ) : (
                    <Badge variant="secondary">{t('Ended')}</Badge>
                )}
            </CardHeader>
            <CardContent className="flex flex-1 flex-col gap-4">
                <div className="max-h-[28rem] flex-1 overflow-y-auto">
                    <ChatThread
                        messages={c.messages}
                        mine="agent"
                        fileUrl={(id) => `${base}/support/chats/${c.id}/files/${id}`}
                    />
                </div>
                {open ? (
                    c.agent_id === null || mine ? (
                        <ChatReply url={`${base}/support/chats/${c.id}/messages`} quickReplies={quickReplies} />
                    ) : (
                        <Button variant="outline" disabled={busy} onClick={() => handOver(String(me))}>
                            {t('Take over this chat')}
                        </Button>
                    )
                ) : null}
            </CardContent>
        </Card>
    );
}

/** A chat a signed-in member started; on the platform the requester is a tenant's user instead. */
function member(c: Conversation) {
    return c.requester_id !== null && !c.tenant;
}
