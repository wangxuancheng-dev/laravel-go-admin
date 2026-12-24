import { Link, router } from '@inertiajs/react';
import { ChartColumn, MessageSquareText } from 'lucide-react';
import { useState } from 'react';

import { ChatReply, ChatThread, type ChatMessage, type QuickReply } from '@/components/chat-thread';
import { Combobox } from '@/components/combobox';
import { EmptyState } from '@/components/empty-state';
import { SelectField } from '@/components/form-fields';
import { FilterField, ListFilters } from '@/components/list-filters';
import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { chatPollInterval, usePollWhile } from '@/lib/poll';
import { useFormatDateTime, useT, type Translate } from '@/lib/i18n';
import { useListQuery } from '@/lib/list-query';
import { cn, useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

import { QuickRepliesDialog } from './QuickRepliesDialog';
import { VisitorAbout, type About, type ChatFacts } from './VisitorAbout';

type Conversation = ChatFacts & {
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

type Status = 'available' | 'busy' | 'away';

type Agent = { id: number; name: string; online: boolean; status: Status; open: number };

type Props = {
    conversations: Conversation[];
    conversation: (Conversation & { messages: ChatMessage[] }) | null;
    about: About | null;
    agents: Agent[];
    me: number;
    my_status: Status;
    filter: { status: string; q: string; agent: number };
    can_manage: boolean;
    quick_replies: QuickReply[];
};

function statusLabels(t: Translate): Record<Status, string> {
    return { available: t('Available'), busy: t('Busy'), away: t('Away') };
}

export default function SupportIndex({
    conversations,
    conversation,
    about,
    agents,
    me,
    my_status,
    filter,
    can_manage,
    quick_replies,
}: Props) {
    const t = useT();
    const base = useBase();
    const { busy, run } = useVisitLock();
    const [managing, setManaging] = useState(false);
    usePollWhile(true, ['conversations', 'conversation', 'agents'], chatPollInterval);
    const list = useListQuery(`${base}/support/chats`, {
        status: filter.status,
        q: filter.q,
        agent: filter.agent ? String(filter.agent) : '',
    });
    const query = new URLSearchParams(Object.entries(list.values).filter(([, v]) => v) as [string, string][]);
    const suffix = query.size > 0 ? `?${query}` : '';
    const labels = statusLabels(t);

    return (
        <Page
            title={t('Support')}
            actions={
                <div className="flex items-end gap-2">
                    <div className="w-36">
                        <SelectField
                            id="support_status"
                            label={t('My status')}
                            value={my_status}
                            disabled={busy}
                            onChange={(status) =>
                                run((opts) =>
                                    router.put(`${base}/support/status`, { status }, { ...opts, preserveScroll: true }),
                                )
                            }
                            options={Object.entries(labels).map(([value, label]) => ({ value, label }))}
                        />
                    </div>
                    {can_manage ? (
                        <Button variant="outline" asChild>
                            <Link href={`${base}/support/stats`}>
                                <ChartColumn className="size-4" />
                                {t('Stats')}
                            </Link>
                        </Button>
                    ) : null}
                    <Button variant="outline" onClick={() => setManaging(true)}>
                        <MessageSquareText className="size-4" />
                        {t('Quick replies')}
                    </Button>
                </div>
            }
        >
            <QuickRepliesDialog replies={quick_replies} open={managing} onOpenChange={setManaging} />
            <ListFilters
                list={list}
                search="q"
                searchPlaceholder={t('Name, email or message')}
                fields={{
                    status: { label: t('Status'), display: (v) => (v === 'closed' ? t('Ended') : t('All')) },
                    agent: {
                        label: t('Agent'),
                        display: (v) => agents.find((a) => String(a.id) === v)?.name ?? v,
                    },
                }}
            >
                <FilterField id="status" label={t('Status')}>
                    <Combobox
                        id="status"
                        className="h-8 min-h-8 w-full sm:w-36"
                        clearable
                        placeholder={t('Open')}
                        options={[
                            { value: 'closed', label: t('Ended') },
                            { value: 'all', label: t('All') },
                        ]}
                        value={list.values.status}
                        onChange={(status) => list.set({ status })}
                    />
                </FilterField>
                <FilterField id="agent" label={t('Agent')}>
                    <Combobox
                        id="agent"
                        className="h-8 min-h-8 w-full sm:w-40"
                        clearable
                        placeholder={t('Everyone')}
                        options={agents.map((a) => ({ value: String(a.id), label: a.name }))}
                        value={list.values.agent}
                        onChange={(agent) => list.set({ agent })}
                    />
                </FilterField>
            </ListFilters>
            <div
                className={cn('mt-4 grid gap-4', about ? 'xl:grid-cols-[20rem_1fr_18rem]' : 'lg:grid-cols-[20rem_1fr]')}
            >
                <Card>
                    <CardContent className="p-0">
                        {conversations.length === 0 ? (
                            <EmptyState
                                title={list.active.length > 0 ? t('No matching chats.') : t('No open chats.')}
                            />
                        ) : (
                            <ul className="divide-y divide-zinc-200 dark:divide-zinc-800">
                                {conversations.map((c) => (
                                    <ConversationRow
                                        key={c.id}
                                        conversation={c}
                                        me={me}
                                        active={c.id === conversation?.id}
                                        suffix={suffix}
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
                {conversation && about ? <VisitorAbout about={about} chat={conversation} /> : null}
            </div>
        </Page>
    );
}

function ConversationRow({
    conversation: c,
    me,
    active,
    suffix,
}: {
    conversation: Conversation;
    me: number;
    active: boolean;
    suffix: string;
}) {
    const t = useT();
    const base = useBase();
    const formatDateTime = useFormatDateTime();
    return (
        <li>
            <Link
                href={`${base}/support/chats/${c.id}${suffix}`}
                preserveScroll
                className={cn(
                    'block px-4 py-3 text-sm hover:bg-zinc-50 dark:hover:bg-zinc-900',
                    active && 'bg-zinc-100 dark:bg-zinc-800',
                )}
            >
                <div className="flex items-center justify-between gap-2">
                    <span className="truncate font-medium">{c.visitor_name}</span>
                    {c.status !== 'open' ? (
                        <Badge variant="secondary">{t('Ended')}</Badge>
                    ) : c.agent_id === null ? (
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
    const labels = statusLabels(t);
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
                                        label: a.online
                                            ? `${a.name} · ${labels[a.status]} · ${t('{count} open', { count: a.open })}`
                                            : t('{name} (offline)', { name: a.name }),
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
                        <ChatReply
                            url={`${base}/support/chats/${c.id}/messages`}
                            quickReplies={quickReplies}
                            notes="toggle"
                        />
                    ) : (
                        <div className="space-y-2">
                            <Button variant="outline" disabled={busy} onClick={() => handOver(String(me))}>
                                {t('Take over this chat')}
                            </Button>
                            <ChatReply url={`${base}/support/chats/${c.id}/messages`} notes="only" />
                        </div>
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
