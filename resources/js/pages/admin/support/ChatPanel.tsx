import { router, useForm } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { Search } from 'lucide-react';

import { ChatSearch } from '@/components/chat-search';
import { ChatReply, ChatThread, type ChatJump, type QuickReply } from '@/components/chat-thread';
import { SelectField, TextareaField } from '@/components/form-fields';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { useT } from '@/lib/i18n';
import { TypingListener, useSendTyping } from '@/lib/chat-alerts';
import { pushed } from '@/lib/poll';
import { useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

import { statusLabels, type Agent, type Thread } from './desk';

/** The open chat: its messages, the reply box, and handing it over or ending it. */
export function ChatPanel({
    conversation: c,
    agents,
    me,
    quickReplies,
    deskChannel,
}: {
    conversation: Thread;
    agents: Agent[];
    me: number;
    quickReplies: QuickReply[];
    /** The private channel the visitor's typing arrives on. */
    deskChannel: string;
}) {
    const t = useT();
    const base = useBase();
    const [typing, setTyping] = useState(false);
    const sendTyping = useSendTyping(`${base}/support/chats/${c.id}/typing`);
    const { busy, run, confirmThen } = useVisitLock();
    const [handing, setHanding] = useState(false);
    const [searching, setSearching] = useState(false);
    const [jump, setJump] = useState<ChatJump>();
    const messagesUrl = `${base}/support/chats/${c.id}/messages`;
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
        <Card className="flex min-h-[32rem] flex-col">
            <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2">
                <div>
                    <CardTitle>{c.visitor_name}</CardTitle>
                    <p className="text-sm text-zinc-500 dark:text-zinc-400">
                        {c.agent ? t('Answered by {name}', { name: c.agent.name }) : t('Waiting for an agent')}
                    </p>
                </div>
                <div className="flex gap-2">
                    <Button
                        variant={searching ? 'outline' : 'ghost'}
                        size="icon"
                        aria-label={t('Search this chat')}
                        onClick={() => setSearching(!searching)}
                    >
                        <Search className="size-4" />
                    </Button>
                    {open ? (
                        <>
                            <Button variant="outline" disabled={busy} onClick={() => setHanding(true)}>
                                {t('Hand over')}
                            </Button>
                            <Button variant="outline" disabled={busy} onClick={end}>
                                {t('End chat')}
                            </Button>
                            {!c.tenant ? (
                                <Button variant="outline" disabled={busy} onClick={block}>
                                    {t('Block')}
                                </Button>
                            ) : null}
                        </>
                    ) : (
                        <Badge variant="secondary">{t('Ended')}</Badge>
                    )}
                </div>
            </CardHeader>
            <CardContent className="flex flex-1 flex-col gap-4">
                {searching ? <ChatSearch url={messagesUrl} onPick={(id) => setJump({ id })} /> : null}
                <ChatThread
                    key={c.id}
                    className="h-[60vh] min-h-80"
                    messages={c.messages}
                    hasOlder={c.has_older}
                    historyUrl={messagesUrl}
                    mine="agent"
                    fileUrl={(id) => `${base}/support/chats/${c.id}/files/${id}`}
                    readAt={c.visitor_read_at}
                    typing={open && typing}
                    jump={jump}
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
                    c.agent_id === null || mine ? (
                        <ChatReply
                            url={`${base}/support/chats/${c.id}/messages`}
                            quickReplies={quickReplies}
                            notes="toggle"
                            onTyping={sendTyping}
                        />
                    ) : (
                        <div className="space-y-2">
                            <Button variant="outline" disabled={busy} onClick={takeOver}>
                                {t('Take over this chat')}
                            </Button>
                            <ChatReply url={`${base}/support/chats/${c.id}/messages`} notes="only" />
                        </div>
                    )
                ) : null}
            </CardContent>
            {open ? <HandoverDialog conversation={c} agents={agents} open={handing} onOpenChange={setHanding} /> : null}
        </Card>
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
