import { Link, router, useForm } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { ArrowRightLeft, Ban, ChevronLeft, CircleStop, EllipsisVertical, Search } from 'lucide-react';

import { ChatSearch } from '@/components/chat-search';
import { ChatReply, type QuickReply } from '@/components/chat-reply';
import { ChatThread, type ChatJump, type ChatMessage, type Quoting } from '@/components/chat-thread';
import { SelectField, TextareaField } from '@/components/form-fields';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useT } from '@/lib/i18n';
import { TypingListener, useSendTyping } from '@/lib/chat-alerts';
import { pushed } from '@/lib/poll';
import { useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

import { statusLabels, visitorKind, type Agent, type Conversation, type Thread, type TranslationProblem } from './desk';

// Radix gives an empty value to the placeholder, so "no category" needs a value of its own.
const noTag = '__none__';

/** The open chat: its messages, the reply box, and handing it over or ending it. */
export function ChatPanel({
    back,
    conversation: c,
    agents,
    me,
    quickReplies,
    deskChannel,
    tags,
    language,
    translationProblem,
}: {
    /** The list of chats, which a small screen shows on its own. */
    back: string;
    conversation: Thread;
    agents: Agent[];
    me: number;
    quickReplies: QuickReply[];
    /** The private channel the visitor's typing arrives on. */
    deskChannel: string;
    /** The categories Settings offer; the chat may keep one since removed. */
    tags: string[];
    /** The language the agent reads, when a provider is set to translate with. */
    language: string | null;
    translationProblem: TranslationProblem | null;
}) {
    const t = useT();
    const base = useBase();
    const [typing, setTyping] = useState(false);
    const sendTyping = useSendTyping(`${base}/support/chats/${c.id}/typing`);
    const { busy, run, confirmThen } = useVisitLock();
    const [handing, setHanding] = useState(false);
    const [searching, setSearching] = useState(false);
    const [quote, setQuote] = useState<Quoting | null>(null);
    const [jump, setJump] = useState<ChatJump>();
    const messagesUrl = `${base}/support/chats/${c.id}/messages`;
    // The agent's own messages and notes, which they may recall or edit while the chat is open.
    const ownMessageUrl = (m: ChatMessage) =>
        open && m.user_id === me && (m.sender === 'agent' || m.sender === 'note') ? `${messagesUrl}/${m.id}` : null;
    const open = c.status === 'open';
    const mine = c.agent_id === me;

    function takeOver() {
        run((opts) =>
            router.put(`${base}/support/chats/${c.id}/agent`, { agent_id: me }, { ...opts, preserveScroll: true }),
        );
    }

    async function block() {
        await confirmThen(
            {
                title: t('Block {name}?', { name: c.visitor_name }),
                description: t('They can no longer start chats or write from this address. Settings can lift it.'),
                confirmLabel: t('Block'),
                destructive: true,
            },
            (opts) => router.post(`${base}/support/chats/${c.id}/block`, {}, opts),
        );
    }

    async function end() {
        await confirmThen({ title: t('End this chat?'), confirmLabel: t('End chat'), destructive: true }, (opts) =>
            router.delete(`${base}/support/chats/${c.id}`, opts),
        );
    }

    return (
        <section className="flex min-h-0 min-w-0 flex-1 flex-col">
            <header className="flex items-center gap-3 border-b border-zinc-200 px-4 py-3 dark:border-zinc-800">
                <Button variant="ghost" size="icon" className="-ml-2 size-8 lg:hidden" asChild>
                    <Link href={back} aria-label={t('Back to chats')}>
                        <ChevronLeft className="size-4" />
                    </Link>
                </Button>
                <Initials name={c.visitor_name} />
                <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1.5">
                        <h2 className="truncate text-sm font-semibold">{c.visitor_name}</h2>
                        <KindBadge conversation={c} />
                    </div>
                    <p className="truncate text-xs text-zinc-500 dark:text-zinc-400">
                        {open
                            ? c.agent
                                ? t('Answered by {name}', { name: c.agent.name })
                                : t('Waiting for an agent')
                            : t('Ended')}
                    </p>
                </div>
                {tags.length > 0 || c.tag ? (
                    <Select
                        value={c.tag ?? noTag}
                        disabled={busy}
                        onValueChange={(tag) =>
                            run((opts) =>
                                router.put(
                                    `${base}/support/chats/${c.id}/tag`,
                                    { tag: tag === noTag ? '' : tag },
                                    { ...opts, preserveScroll: true },
                                ),
                            )
                        }
                    >
                        <SelectTrigger className="h-8 w-32 text-xs" aria-label={t('Category')}>
                            <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                            <SelectItem value={noTag}>{t('Uncategorized')}</SelectItem>
                            {[...new Set([...tags, ...(c.tag ? [c.tag] : [])])].map((tag) => (
                                <SelectItem key={tag} value={tag}>
                                    {tag}
                                </SelectItem>
                            ))}
                        </SelectContent>
                    </Select>
                ) : null}
                <Button
                    variant={searching ? 'outline' : 'ghost'}
                    size="icon"
                    className="size-8"
                    aria-label={t('Search this chat')}
                    onClick={() => setSearching(!searching)}
                >
                    <Search className="size-4" />
                </Button>
                {open ? (
                    <>
                        <Button
                            size="sm"
                            variant="outline"
                            disabled={busy}
                            aria-label={t('Hand over')}
                            onClick={() => setHanding(true)}
                        >
                            <ArrowRightLeft className="size-3.5" />
                            <span className="hidden sm:inline">{t('Hand over')}</span>
                        </Button>
                        <DropdownMenu>
                            <DropdownMenuTrigger asChild>
                                <Button variant="ghost" size="icon" className="size-8" aria-label={t('More')}>
                                    <EllipsisVertical className="size-4" />
                                </Button>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent align="end">
                                <DropdownMenuItem disabled={busy} onSelect={end}>
                                    <CircleStop className="size-4" />
                                    {t('End chat')}
                                </DropdownMenuItem>
                                {!c.tenant ? (
                                    <DropdownMenuItem disabled={busy} onSelect={block} className="text-red-600">
                                        <Ban className="size-4" />
                                        {t('Block')}
                                    </DropdownMenuItem>
                                ) : null}
                            </DropdownMenuContent>
                        </DropdownMenu>
                    </>
                ) : null}
            </header>
            {translationProblem ? (
                <p
                    role="alert"
                    className="border-b border-red-200 bg-red-50 px-4 py-2 text-xs text-red-900 dark:border-red-900 dark:bg-red-950 dark:text-red-100"
                >
                    {t('Translation is not working: {reason}', { reason: translationProblem.reason })}
                </p>
            ) : null}
            {searching ? (
                <div className="border-b border-zinc-200 px-4 py-3 dark:border-zinc-800">
                    <ChatSearch url={messagesUrl} onPick={(id) => setJump({ id })} />
                </div>
            ) : null}
            <ChatThread
                key={c.id}
                className="flex-1 bg-zinc-50/70 dark:bg-zinc-900/40"
                messages={c.messages}
                hasOlder={c.has_older}
                historyUrl={messagesUrl}
                mine="agent"
                fileUrl={(id) => `${base}/support/chats/${c.id}/files/${id}`}
                recallMinutes={c.recall_minutes}
                recallUrl={ownMessageUrl}
                editMinutes={c.edit_minutes}
                editsUrl={(m) => `${messagesUrl}/${m.id}/edits`}
                editUrl={ownMessageUrl}
                reactUrl={(m) => (open ? `${messagesUrl}/${m.id}/reactions` : null)}
                translate={language ? { url: (m) => `${messagesUrl}/${m.id}/translations`, language } : undefined}
                hideUrl={(m) => `${messagesUrl}/${m.id}/hides`}
                readAt={c.visitor_read_at}
                typing={open && typing}
                jump={jump}
                onQuote={open ? setQuote : undefined}
            />
            {pushed ? (
                <TypingListener
                    channel={deskChannel}
                    visibility="private"
                    id={c.id}
                    from="visitor"
                    onTyping={setTyping}
                />
            ) : null}
            {open ? (
                <footer className="space-y-2 border-t border-zinc-200 p-3 dark:border-zinc-800">
                    {c.agent_id === null || mine ? (
                        <ChatReply
                            url={messagesUrl}
                            quickReplies={quickReplies}
                            notes="toggle"
                            onTyping={sendTyping}
                            translate={
                                language
                                    ? {
                                          url: `${base}/support/chats/${c.id}/translations`,
                                          language: c.visitor_language,
                                      }
                                    : undefined
                            }
                            quote={quote}
                            onClearQuote={() => setQuote(null)}
                        />
                    ) : (
                        <>
                            <div className="flex items-center justify-between gap-2 text-sm text-zinc-500 dark:text-zinc-400">
                                <span>{t('Answered by {name}', { name: c.agent?.name ?? '' })}</span>
                                <Button size="sm" variant="outline" disabled={busy} onClick={takeOver}>
                                    {t('Take over this chat')}
                                </Button>
                            </div>
                            <ChatReply
                                url={messagesUrl}
                                notes="only"
                                quote={quote}
                                onClearQuote={() => setQuote(null)}
                            />
                        </>
                    )}
                </footer>
            ) : null}
            {open ? <HandoverDialog conversation={c} agents={agents} open={handing} onOpenChange={setHanding} /> : null}
        </section>
    );
}

/** A person's initials in a circle, standing in for a photo. */
export function Initials({ name }: { name: string }) {
    return (
        <span className="flex size-9 shrink-0 items-center justify-center rounded-full bg-zinc-200 text-sm font-medium text-zinc-700 uppercase dark:bg-zinc-800 dark:text-zinc-200">
            {Array.from(name.trim())[0] ?? '?'}
        </span>
    );
}

/** Tells a signed-in member from a visitor who typed a name. */
export function KindBadge({ conversation }: { conversation: Conversation }) {
    const t = useT();
    const kind = visitorKind(conversation);
    return (
        <Badge variant={kind === 'Visitor' ? 'outline' : 'default'} className="shrink-0 px-1.5 py-0 text-[10px]">
            {t(kind)}
        </Badge>
    );
}

/** Pass the chat to another agent, with a note only agents see. */
function HandoverDialog({
    conversation: c,
    agents,
    open,
    onOpenChange,
}: {
    conversation: Thread;
    agents: Agent[];
    open: boolean;
    onOpenChange: (open: boolean) => void;
}) {
    const t = useT();
    const base = useBase();
    const labels = statusLabels(t);
    const form = useForm({ agent_id: '', note: '' });
    const others = agents.filter((a) => a.id !== c.agent_id);

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({ ...data, agent_id: Number(data.agent_id) }));
        form.put(`${base}/support/chats/${c.id}/agent`, {
            preserveScroll: true,
            onSuccess: () => {
                form.reset();
                onOpenChange(false);
            },
        });
    }

    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent>
                <DialogTitle>{t('Hand over this chat')}</DialogTitle>
                <form className="space-y-4" onSubmit={submit}>
                    <SelectField
                        id="handover_agent"
                        label={t('To')}
                        value={form.data.agent_id}
                        onChange={(value) => form.setData('agent_id', value)}
                        options={others.map((a) => ({
                            value: String(a.id),
                            label: `${a.name} · ${labels[a.status]} · ${t('{count} open', { count: a.open })}`,
                        }))}
                        error={form.errors.agent_id}
                    />
                    <TextareaField
                        id="handover_note"
                        label={t('Note for them')}
                        hint={t('Only agents see it.')}
                        rows={3}
                        maxLength={2000}
                        value={form.data.note}
                        onChange={(e) => form.setData('note', e.target.value)}
                        error={form.errors.note}
                    />
                    <div className="flex justify-end gap-2">
                        <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
                            {t('Cancel')}
                        </Button>
                        <Button disabled={form.processing || form.data.agent_id === ''}>{t('Hand over')}</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}
