import { Head, Link, router } from '@inertiajs/react';
import { ChartColumn, MessageSquareText } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';

import { type QuickReply } from '@/components/chat-thread';
import { Combobox } from '@/components/combobox';
import { EmptyState } from '@/components/empty-state';
import { SelectField } from '@/components/form-fields';
import { FilterField, ListFilters } from '@/components/list-filters';
import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { formatRelative, useFormatDateTime, useLocale, useT } from '@/lib/i18n';
import { useListQuery } from '@/lib/list-query';
import { chatPollInterval, usePollWhile } from '@/lib/poll';
import { cn, useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

import { ChatPanel } from './ChatPanel';
import { isMember, statusLabels, type Agent, type Conversation, type Status, type Thread } from './desk';
import { QuickRepliesDialog } from './QuickRepliesDialog';
import { VisitorAbout, type About } from './VisitorAbout';

type Tab = 'mine' | 'queue' | 'open' | 'history';

type Props = {
    conversations: Conversation[];
    conversation: Thread | null;
    counts: Record<'mine' | 'queue' | 'open' | 'awaiting', number>;
    about: About | null;
    agents: Agent[];
    me: number;
    is_agent: boolean;
    my_status: Status;
    filter: { tab: Tab; q: string; agent: number };
    can_manage: boolean;
    quick_replies: QuickReply[];
};

export default function SupportIndex({
    conversations,
    conversation,
    counts,
    about,
    agents,
    me,
    is_agent,
    my_status,
    filter,
    can_manage,
    quick_replies,
}: Props) {
    const t = useT();
    const base = useBase();
    const [managing, setManaging] = useState(false);
    usePollWhile(true, ['conversations', 'conversation', 'counts', 'agents'], chatPollInterval);
    const list = useListQuery(`${base}/support/chats`, {
        tab: filter.tab,
        q: filter.q,
        agent: filter.agent ? String(filter.agent) : '',
    });
    const query = new URLSearchParams(Object.entries(list.values).filter(([, v]) => v) as [string, string][]);
    const suffix = query.size > 0 ? `?${query}` : '';
    // Agents hear about their own unanswered chats and the queue; overseers about the queue.
    const alerts = (is_agent ? counts.awaiting : 0) + counts.queue;
    useChime(alerts);

    const tabs: [Tab, string, number | null][] = [
        ['mine', t('Mine'), counts.mine],
        ['queue', t('Queue'), counts.queue],
        ['open', t('All open'), counts.open],
        ['history', t('History'), null],
    ];

    return (
        <Page
            title={t('Support')}
            actions={
                <div className="flex items-end gap-2">
                    {is_agent ? <StatusPicker status={my_status} /> : null}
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
            {alerts > 0 ? <Head title={`(${alerts}) ${t('Support')}`} /> : null}
            <QuickRepliesDialog replies={quick_replies} open={managing} onOpenChange={setManaging} />
            {is_agent ? <StatusBanner status={my_status} /> : null}
            <div className="space-y-3">
                <Tabs value={list.values.tab} onValueChange={(tab) => list.set({ tab })}>
                    <TabsList>
                        {tabs.map(([tab, label, count]) => (
                            <TabsTrigger key={tab} value={tab}>
                                {label}
                                {count ? <span className="ml-1.5 text-xs opacity-70">{count}</span> : null}
                            </TabsTrigger>
                        ))}
                    </TabsList>
                </Tabs>
                <ListFilters
                    list={list}
                    search="q"
                    searchPlaceholder={t('Name, email or message')}
                    fields={{
                        agent: {
                            label: t('Agent'),
                            display: (v) => agents.find((a) => String(a.id) === v)?.name ?? v,
                        },
                    }}
                >
                    {list.values.tab === 'open' || list.values.tab === 'history' ? (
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
                    ) : null}
                </ListFilters>
            </div>
            <div
                className={cn('mt-4 grid gap-4', about ? 'xl:grid-cols-[20rem_1fr_18rem]' : 'lg:grid-cols-[20rem_1fr]')}
            >
                <Card>
                    <CardContent className="p-0">
                        {conversations.length === 0 ? (
                            <EmptyState title={list.values.q ? t('No matching chats.') : t('No chats here.')} />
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

function StatusPicker({ status }: { status: Status }) {
    const t = useT();
    const base = useBase();
    const { busy, run } = useVisitLock();
    return (
        <div className="w-36">
            <SelectField
                id="support_status"
                label={t('My status')}
                value={status}
                disabled={busy}
                onChange={(next) =>
                    run((opts) =>
                        router.put(`${base}/support/status`, { status: next }, { ...opts, preserveScroll: true }),
                    )
                }
                options={Object.entries(statusLabels(t)).map(([value, label]) => ({ value, label }))}
            />
        </div>
    );
}

function StatusBanner({ status }: { status: Status }) {
    const t = useT();
    const taking = status === 'available';
    return (
        <p
            className={cn(
                'mb-4 rounded-md border px-3 py-2 text-sm',
                taking
                    ? 'border-emerald-300 bg-emerald-50 text-emerald-900 dark:border-emerald-800 dark:bg-emerald-950 dark:text-emerald-100'
                    : 'border-zinc-200 bg-zinc-50 text-zinc-700 dark:border-zinc-800 dark:bg-zinc-900 dark:text-zinc-300',
            )}
        >
            {taking
                ? t('You are taking new chats while this page is open.')
                : t('You are not taking new chats. Set your status to Taking chats to get them.')}
        </p>
    );
}

/** Chimes when count goes up: a new chat waits, or a visitor wrote to one of the agent's. */
function useChime(count: number) {
    const last = useRef(count);
    useEffect(() => {
        if (count > last.current) chime();
        last.current = count;
    }, [count]);
}

function chime() {
    try {
        const audio = new AudioContext();
        const tone = audio.createOscillator();
        const gain = audio.createGain();
        tone.frequency.value = 880;
        gain.gain.setValueAtTime(0.15, audio.currentTime);
        gain.gain.exponentialRampToValueAtTime(0.001, audio.currentTime + 0.4);
        tone.connect(gain).connect(audio.destination);
        tone.start();
        tone.stop(audio.currentTime + 0.4);
        tone.onended = () => void audio.close();
    } catch {
        // Browsers refuse sound before the page has been clicked; the title count still shows.
    }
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
    const locale = useLocale();
    const formatDateTime = useFormatDateTime();
    const awaiting = c.status === 'open' && c.awaiting_since !== null;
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
                    <span className="flex min-w-0 items-center gap-2">
                        {awaiting ? <span aria-hidden className="size-2 shrink-0 rounded-full bg-red-500" /> : null}
                        <span className="truncate font-medium">{c.visitor_name}</span>
                    </span>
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
                    {awaiting ? (
                        <span className="text-red-600 dark:text-red-400">
                            {t('Awaiting reply {since}', {
                                since: formatRelative(locale, c.awaiting_since!, Date.now()),
                            })}
                        </span>
                    ) : (
                        [
                            c.tenant?.name,
                            isMember(c) ? t('Member') : '',
                            c.visitor_language,
                            c.last_message_at ? formatDateTime(c.last_message_at) : '',
                        ]
                            .filter(Boolean)
                            .join(' · ')
                    )}
                </div>
            </Link>
        </li>
    );
}
