import { Link, router } from '@inertiajs/react';
import { ChartColumn, MessageSquareText, MessagesSquare, Settings, VolumeX } from 'lucide-react';
import { useState } from 'react';

import { type QuickReply } from '@/components/chat-reply';
import { Combobox } from '@/components/combobox';
import { EmptyState } from '@/components/empty-state';
import { FilterField, ListFilters } from '@/components/list-filters';
import { Page } from '@/components/page';
import { PageTitle } from '@/components/page-title';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { useChatDays } from '@/lib/chat-history';
import { formatRelative, useLocale, useT } from '@/lib/i18n';
import { useAlertPrefs, useMessageAlert, useSoundBlocked } from '@/lib/chat-alerts';
import { useConsoleTabTitle } from '@/lib/console-tabs';
import { useListQuery } from '@/lib/list-query';
import { chatPollInterval, usePollWhile } from '@/lib/poll';
import { cn, useBase, useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

import { AlertsMenu } from './AlertsMenu';
import { ChatPanel, Initials, KindBadge } from './ChatPanel';
import { statusLabels, type Agent, type Conversation, type Status, type Thread, type TranslationProblem } from './desk';
import { QuickRepliesDialog } from './QuickRepliesDialog';
import { VisitorAbout, type About } from './VisitorAbout';

type Tab = 'mine' | 'queue' | 'open' | 'history';

type Props = {
    conversations: Conversation[];
    /** The last thing said in each chat, by chat id. */
    previews: Record<number, string>;
    conversation: Thread | null;
    counts: Record<'mine' | 'queue' | 'open' | 'awaiting', number>;
    about: About | null;
    agents: Agent[];
    me: number;
    desk_channel: string;
    is_agent: boolean;
    my_status: Status;
    filter: { tab: Tab; q: string; agent: number; tag: string };
    can_manage: boolean;
    quick_replies: QuickReply[];
    tags: string[];
    /** The newest visitor message in the chats this reader hears about. */
    latest_ask: number;
    /** Whether a provider is set to translate messages with. */
    can_translate: boolean;
    /** The language this reader has messages translated into. */
    language: string;
    translation_problem: TranslationProblem | null;
};

export default function SupportIndex({
    conversations,
    previews,
    conversation,
    counts,
    about,
    agents,
    me,
    desk_channel,
    is_agent,
    my_status,
    filter,
    can_manage,
    quick_replies,
    tags,
    latest_ask,
    can_translate,
    language,
    translation_problem,
}: Props) {
    const t = useT();
    const base = useBase();
    const can = useCan();
    const [managing, setManaging] = useState(false);
    usePollWhile(
        true,
        ['conversations', 'previews', 'conversation', 'counts', 'agents', 'latest_ask', 'translation_problem'],
        chatPollInterval,
    );
    const list = useListQuery(`${base}/support/chats`, {
        tab: filter.tab,
        q: filter.q,
        agent: filter.agent ? String(filter.agent) : '',
        tag: filter.tag,
    });
    // Each open chat is a tab of its own, so it goes by the visitor's name.
    useConsoleTabTitle(conversation?.visitor_name ?? '');
    const query = new URLSearchParams(Object.entries(list.values).filter(([, v]) => v) as [string, string][]);
    const suffix = query.size > 0 ? `?${query}` : '';
    // Agents hear about their own unanswered chats and the queue; overseers about the queue.
    const alerts = (is_agent ? counts.awaiting : 0) + counts.queue;
    const [alertPrefs, setAlertPrefs] = useAlertPrefs();
    useMessageAlert(latest_ask, alertPrefs, t('Support'), t('A visitor sent a message.'));
    const soundBlocked = useSoundBlocked(alertPrefs.sound);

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
                <div className="flex items-center gap-2">
                    <AlertsMenu prefs={alertPrefs} onChange={setAlertPrefs} />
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
                    {can('settings.view') ? (
                        <Button variant="outline" size="icon" asChild>
                            <Link href={`${base}/support/settings`} aria-label={t('Support settings')}>
                                <Settings className="size-4" />
                            </Link>
                        </Button>
                    ) : null}
                </div>
            }
        >
            {alerts > 0 ? <PageTitle title={`(${alerts}) ${t('Support')}`} /> : null}
            <QuickRepliesDialog replies={quick_replies} open={managing} onOpenChange={setManaging} />
            {soundBlocked ? (
                <p className="mb-3 flex items-center gap-2 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-sm text-amber-800 dark:border-amber-900 dark:bg-amber-950/40 dark:text-amber-300">
                    <VolumeX className="size-4 shrink-0" />
                    {t('The browser is holding back alert sounds. Click anywhere on the page to allow them.')}
                </p>
            ) : null}
            {/* Below lg there is room for the list or the chat, not both. */}
            <div className={cn('flex-wrap items-end justify-between gap-3', conversation ? 'hidden lg:flex' : 'flex')}>
                <Tabs value={list.values.tab} onValueChange={(tab) => list.set({ tab })}>
                    <TabsList>
                        {tabs.map(([tab, label, count]) => (
                            <TabsTrigger key={tab} value={tab}>
                                {label}
                                {count ? (
                                    <span className="ml-1.5 rounded-full bg-zinc-200 px-1.5 text-[11px] leading-4 dark:bg-zinc-700">
                                        {count}
                                    </span>
                                ) : null}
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
                        tag: { label: t('Category') },
                    }}
                >
                    {tags.length > 0 ? (
                        <FilterField id="tag" label={t('Category')}>
                            <Combobox
                                id="tag"
                                className="h-8 min-h-8 w-full sm:w-36"
                                clearable
                                placeholder={t('Any category')}
                                options={tags.map((tag) => ({ value: tag, label: tag }))}
                                value={list.values.tag}
                                onChange={(tag) => list.set({ tag })}
                            />
                        </FilterField>
                    ) : null}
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
                className={cn(
                    'flex min-h-[26rem] flex-col overflow-hidden lg:h-[calc(100dvh-17rem)] rounded-xl border border-zinc-200 bg-white shadow-xs lg:flex-row dark:border-zinc-800 dark:bg-zinc-950',
                    conversation ? 'h-[calc(100dvh-13rem)] lg:mt-3' : 'mt-3 h-[calc(100dvh-17rem)]',
                )}
            >
                <aside
                    className={cn(
                        'min-h-0 w-full flex-1 flex-col border-zinc-200 lg:w-72 lg:flex-none lg:border-r xl:w-64 2xl:w-80 dark:border-zinc-800',
                        conversation ? 'hidden lg:flex' : 'flex',
                    )}
                >
                    {conversations.length === 0 ? (
                        <EmptyState title={list.values.q ? t('No matching chats.') : t('No chats here.')} />
                    ) : (
                        <ul className="flex-1 overflow-y-auto">
                            {conversations.map((c) => (
                                <ConversationRow
                                    key={c.id}
                                    conversation={c}
                                    preview={previews[c.id]}
                                    me={me}
                                    active={c.id === conversation?.id}
                                    suffix={suffix}
                                />
                            ))}
                        </ul>
                    )}
                </aside>
                {conversation ? (
                    <ChatPanel
                        key={conversation.id}
                        back={`${base}/support/chats${suffix}`}
                        conversation={conversation}
                        agents={agents}
                        me={me}
                        quickReplies={quick_replies}
                        deskChannel={desk_channel}
                        tags={tags}
                        language={can_translate ? language : null}
                        translationProblem={translation_problem}
                    />
                ) : (
                    <div className="hidden flex-1 flex-col items-center justify-center gap-3 text-sm lg:flex text-zinc-500 dark:text-zinc-400">
                        <MessagesSquare className="size-10 text-zinc-300 dark:text-zinc-700" />
                        {t('Choose a chat.')}
                    </div>
                )}
                {conversation && about ? (
                    <aside className="hidden w-64 shrink-0 overflow-y-auto border-l 2xl:w-72 border-zinc-200 xl:block dark:border-zinc-800">
                        <VisitorAbout about={about} chat={conversation} />
                    </aside>
                ) : null}
            </div>
        </Page>
    );
}

const statusDots: Record<Status, string> = {
    available: 'bg-emerald-500',
    busy: 'bg-amber-500',
    offline: 'bg-zinc-400',
};

function StatusPicker({ status }: { status: Status }) {
    const t = useT();
    const base = useBase();
    const { busy, run } = useVisitLock();
    return (
        <Select
            value={status}
            disabled={busy}
            onValueChange={(next) =>
                run((opts) => router.put(`${base}/support/status`, { status: next }, { ...opts, preserveScroll: true }))
            }
        >
            <SelectTrigger className="w-auto whitespace-nowrap" aria-label={t('My status')}>
                <SelectValue />
            </SelectTrigger>
            <SelectContent>
                {Object.entries(statusLabels(t)).map(([value, label]) => (
                    <SelectItem key={value} value={value}>
                        <span className="flex items-center gap-2">
                            <span className={cn('size-2 shrink-0 rounded-full', statusDots[value as Status])} />
                            {label}
                        </span>
                    </SelectItem>
                ))}
                <p className="max-w-56 px-2 py-1.5 text-xs text-zinc-500 dark:text-zinc-400">
                    {t('New chats come to you only while this page is open.')}
                </p>
            </SelectContent>
        </Select>
    );
}

function ConversationRow({
    conversation: c,
    preview,
    me,
    active,
    suffix,
}: {
    conversation: Conversation;
    preview?: string;
    me: number;
    active: boolean;
    suffix: string;
}) {
    const t = useT();
    const base = useBase();
    const locale = useLocale();
    const days = useChatDays();
    const awaiting = c.status === 'open' && c.awaiting_since !== null;
    const at = c.last_message_at;
    const meta = [c.tenant?.name, c.visitor_language].filter(Boolean).join(' · ');
    return (
        <li>
            <Link
                href={`${base}/support/chats/${c.id}${suffix}`}
                preserveScroll
                className={cn(
                    'flex gap-3 border-l-2 px-3 py-3 text-sm transition-colors',
                    active
                        ? 'border-zinc-900 bg-zinc-100 dark:border-zinc-100 dark:bg-zinc-800/70'
                        : 'border-transparent hover:bg-zinc-50 dark:hover:bg-zinc-900',
                )}
            >
                <span className="relative">
                    <Initials name={c.visitor_name} />
                    {awaiting ? (
                        <span
                            aria-hidden
                            className="absolute -top-0.5 -right-0.5 size-3 rounded-full bg-red-500 ring-2 ring-white dark:ring-zinc-950"
                        />
                    ) : null}
                </span>
                <span className="min-w-0 flex-1">
                    <span className="flex items-baseline justify-between gap-2">
                        <span className="flex min-w-0 items-center gap-1.5">
                            <span className="truncate font-medium">{c.visitor_name}</span>
                            <KindBadge conversation={c} />
                        </span>
                        {at ? (
                            <span className="shrink-0 text-[11px] text-zinc-400 dark:text-zinc-500">
                                {days.dayOf(at) === days.dayOf(new Date().toISOString())
                                    ? days.time(at)
                                    : days.label(at)}
                            </span>
                        ) : null}
                    </span>
                    <span className="block truncate text-xs text-zinc-500 dark:text-zinc-400">{preview ?? meta}</span>
                    <span className="mt-1.5 flex items-center gap-1.5 text-[11px]">
                        {c.status !== 'open' ? (
                            <Badge variant="secondary" className="px-1.5 py-0 text-[10px]">
                                {t('Ended')}
                            </Badge>
                        ) : c.agent_id === null ? (
                            <Badge className="px-1.5 py-0 text-[10px]">{t('Waiting')}</Badge>
                        ) : c.agent_id === me ? (
                            <Badge variant="success" className="px-1.5 py-0 text-[10px]">
                                {t('Mine')}
                            </Badge>
                        ) : (
                            <Badge variant="secondary" className="px-1.5 py-0 text-[10px]">
                                {c.agent?.name}
                            </Badge>
                        )}
                        {c.tag ? (
                            <Badge variant="outline" className="px-1.5 py-0 text-[10px]">
                                {c.tag}
                            </Badge>
                        ) : null}
                        {awaiting ? (
                            <span className="truncate text-red-600 dark:text-red-400">
                                {t('Awaiting reply {since}', {
                                    since: formatRelative(locale, c.awaiting_since!, Date.now()),
                                })}
                            </span>
                        ) : preview ? (
                            <span className="truncate text-zinc-400 dark:text-zinc-500">{meta}</span>
                        ) : null}
                    </span>
                </span>
            </Link>
        </li>
    );
}
