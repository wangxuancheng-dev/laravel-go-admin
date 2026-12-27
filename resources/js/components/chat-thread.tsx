import { router, useForm } from '@inertiajs/react';
import {
    ArrowDown,
    Copy,
    FileText,
    Info,
    Languages,
    MessageSquareX,
    Pencil,
    Smile,
    Star,
    Trash2,
    Undo2,
} from 'lucide-react';
import { Fragment, useEffect, useEffectEvent, useLayoutEffect, useRef, useState, type FormEvent } from 'react';

import { MessageMenu, MoreMenu, reactionEmojis, type MessageAction } from '@/components/chat-message-menu';
import { LanguagePicker, useMessageTranslation } from '@/components/chat-translate';
import { useConfirm } from '@/components/confirm-dialog';
import { useCopy } from '@/components/copy-button';
import { FieldError } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { Textarea } from '@/components/ui/textarea';
import { useChatDays, useChatHistory } from '@/lib/chat-history';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { ImageLightbox } from '@/components/image-lightbox';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { requestJSON } from '@/lib/http';
import { linkParts } from '@/lib/linkify';
import { cn } from '@/lib/utils';

export type ChatMessage = {
    id: number;
    sender: string;
    body: string;
    translation: string;
    attachment_name: string | null;
    attachment_type: string | null;
    /** The earlier message this one quotes, cut short. */
    reply_to?: {
        id: number;
        sender: string;
        body: string;
        attachment_name: string | null;
        attachment_type: string | null;
        recalled: boolean;
    };
    /** Its writer took it back; only a line saying so is left. */
    recalled?: boolean;
    /** Its agent changed its words after sending. */
    edited?: boolean;
    /** The agent who wrote it, shown to agents only. */
    user_id?: number;
    /** Each emoji readers gave it, how many, and whether the reader did. */
    reactions?: { emoji: string; count: number; mine: boolean }[];
    created_at: string;
};

/** A message picked to quote in the next reply: who wrote it, and what it said. */
export type Quoting = { id: number; label: string; text: string; image?: string };

/** Who wrote a quoted message, as either side reads it. */
function useSenderLabel() {
    const t = useT();
    return (sender: string) =>
        sender === 'visitor' ? t('Visitor') : sender === 'note' ? t('Internal note') : t('Agent');
}

/** Where a page asks the thread to scroll: a fresh object each time, so the same message can be jumped to twice. */
export type ChatJump = { id: number };

/**
 * A chat's messages in their own scrolling box, oldest first, opening at the latest. Scrolling to the top loads
 * earlier ones from `historyUrl` (while `hasOlder`); a reader who scrolled up stays put as messages arrive and gets
 * a button down to them. `mine` is the sender shown on the right, with the canned lines agents send (`bot`) on
 * their side. A translation, when there is one, is shown with the original a click away. `fileUrl` is where the
 * reader's page serves a message's file. `readAt` is when the other side last read the chat, marking the reader's
 * latest message read; `typing` shows the other side typing; `jump` scrolls to a message, loading back to it.
 */
export function ChatThread({
    messages,
    hasOlder,
    historyUrl,
    mine,
    fileUrl,
    readAt,
    typing,
    jump,
    onQuote,
    recallUrl,
    recallMinutes = 0,
    editUrl,
    editMinutes = 0,
    editsUrl,
    reactUrl,
    hideUrl,
    translate,
    className,
}: {
    messages: ChatMessage[];
    hasOlder: boolean;
    historyUrl: string;
    mine: string;
    fileUrl: (messageId: number) => string;
    readAt?: string | null;
    typing?: boolean;
    jump?: ChatJump;
    /** Offers to quote each message in a reply. */
    onQuote?: (quoting: Quoting) => void;
    /** Where the reader recalls a message of theirs, null for others' messages. */
    recallUrl?: (message: ChatMessage) => string | null;
    /** How long after sending a message may be recalled; 0 never. */
    recallMinutes?: number;
    /** Where the reader edits a message of theirs, null for those they can't. */
    editUrl?: (message: ChatMessage) => string | null;
    /** How long after sending a message's words may be changed; 0 never. */
    editMinutes?: number;
    /** Where an edited message's earlier words are listed, for readers who may see them. */
    editsUrl?: (message: ChatMessage) => string;
    /** Where the reader gives a message their reaction, while they may. */
    reactUrl?: (message: ChatMessage) => string | null;
    /** Where the reader deletes a message for themselves alone. */
    hideUrl: (message: ChatMessage) => string;
    /** Where the reader has a message translated, and the language they read, when they may. */
    translate?: { url: (message: ChatMessage) => string; language: string };
    className?: string;
}) {
    const t = useT();
    const confirm = useConfirm();
    const days = useChatDays();
    const senderLabel = useSenderLabel();
    const { all, more, loading, loadOlder, loadUntil, drop } = useChatHistory(messages, hasOlder, historyUrl);
    const box = useRef<HTMLDivElement>(null);
    // The box's height before earlier messages were added above, to keep the reader's place.
    const heightBefore = useRef<number | null>(null);
    // The latest message when the reader scrolled up from the bottom; null while they're at it.
    const [awayAt, setAwayAt] = useState<number | null>(null);
    const [flash, setFlash] = useState<number | null>(null);
    const last = all.at(-1);
    const ownSide = (sender: string) => sender === mine || sender === 'note' || (mine === 'agent' && sender === 'bot');
    const lastOwn = all.findLast((m) => m.sender === mine);
    // The dots last a few seconds past the other side's last keystroke; the message they were typing ends them.
    const lastTheirs = all.findLast((m) => !ownSide(m.sender))?.id;
    const [typingFrom, setTypingFrom] = useState({ typing, lastTheirs });
    if (typingFrom.typing !== typing) setTypingFrom({ typing, lastTheirs });
    const showTyping = typing && typingFrom.lastTheirs === lastTheirs;
    const unseen = awayAt === null ? 0 : all.filter((m) => m.id > awayAt && !ownSide(m.sender)).length;

    function toBottom() {
        if (box.current) box.current.scrollTop = box.current.scrollHeight;
    }

    // Only a new message or the typing line moves the reader, not their scrolling away.
    const follow = useEffectEvent(() => {
        if (awayAt === null || last?.sender === mine) toBottom();
    });
    useLayoutEffect(() => follow(), [last?.id, showTyping]);

    // The box shrinks as the composer grows (a quote, a file); a reader at the bottom stays there.
    const keepBottom = useEffectEvent(() => {
        if (awayAt === null) toBottom();
    });
    useEffect(() => {
        if (!box.current) return;
        const observer = new ResizeObserver(() => keepBottom());
        observer.observe(box.current);
        return () => observer.disconnect();
    }, []);

    useLayoutEffect(() => {
        const el = box.current;
        if (el && heightBefore.current !== null) {
            el.scrollTop += el.scrollHeight - heightBefore.current;
            heightBefore.current = null;
        }
    }, [all[0]?.id]);

    // Recalling and editing are offered for the reader's own messages within the time the server allows.
    const within = (message: ChatMessage, minutes: number) =>
        Date.now() - new Date(message.created_at).getTime() <= minutes * 60_000;

    function recallFor(message: ChatMessage) {
        const url = recallUrl?.(message);
        if (!url || !within(message, recallMinutes)) return undefined;
        const recall = () => router.delete(url, { preserveScroll: true, preserveState: true });
        if (mine !== 'visitor') return recall;
        // Agents still see what it said, so visitors hear it before they recall.
        return () =>
            void confirm({
                title: t('Recall this message?'),
                description: t('It is hidden from the chat, but agents can still see what it said.'),
                confirmLabel: t('Recall'),
            }).then((yes) => yes && recall());
    }

    async function hide(message: ChatMessage) {
        const yes = await confirm({
            title: t('Delete this message?'),
            description: t('Only you stop seeing it. Everyone else in the chat still does.'),
            confirmLabel: t('Delete'),
            destructive: true,
        });
        if (!yes) return;
        router.post(
            hideUrl(message),
            {},
            { preserveScroll: true, preserveState: true, onSuccess: () => drop(message.id) },
        );
    }

    function reactFor(message: ChatMessage) {
        const url = reactUrl?.(message);
        if (!url) return undefined;
        return (emoji: string) => router.post(url, { emoji }, { preserveScroll: true, preserveState: true });
    }

    function show(id: number) {
        void loadUntil(id).then(() => setFlash(id));
    }
    const goTo = useEffectEvent(show);
    useEffect(() => {
        if (jump) goTo(jump.id);
    }, [jump]);

    useLayoutEffect(() => {
        const el = box.current?.querySelector<HTMLElement>(`[data-message="${flash}"]`);
        if (!box.current || !el) return;
        box.current.scrollTop = el.offsetTop - box.current.clientHeight / 3;
        const done = setTimeout(() => setFlash(null), 2000);
        return () => clearTimeout(done);
    }, [flash]);

    function onScroll() {
        const el = box.current;
        if (!el) return;
        const atBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 80;
        if (atBottom !== (awayAt === null)) setAwayAt(atBottom ? null : (last?.id ?? 0));
        if (el.scrollTop < 80) loadOlder(() => (heightBefore.current = el.scrollHeight));
    }

    // Messages one sender wrote within a few minutes of each other read as one block, timed once at its end.
    const joined = (a?: ChatMessage, b?: ChatMessage) =>
        !!a &&
        !!b &&
        a.sender === b.sender &&
        a.sender !== 'system' &&
        days.dayOf(a.created_at) === days.dayOf(b.created_at) &&
        Date.parse(b.created_at) - Date.parse(a.created_at) < 5 * 60_000;

    return (
        <div className={cn('relative min-h-0', className)}>
            <div
                ref={box}
                onScroll={onScroll}
                className="@container relative h-full overflow-y-auto overscroll-contain px-4"
            >
                <div className="flex flex-col py-4">
                    {more ? (
                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            className="self-center text-xs text-zinc-500"
                            disabled={loading}
                            onClick={() => loadOlder(() => (heightBefore.current = box.current?.scrollHeight ?? null))}
                        >
                            {loading ? t('Loading…') : t('Load earlier messages')}
                        </Button>
                    ) : null}
                    {all.map((message, i) => {
                        const newDay = i === 0 || days.dayOf(all[i - 1].created_at) !== days.dayOf(message.created_at);
                        const withPrevious = !newDay && joined(all[i - 1], message);
                        return (
                            <Fragment key={message.id}>
                                {newDay ? (
                                    <div className="my-3 flex items-center gap-3 text-xs text-zinc-400 dark:text-zinc-500">
                                        <span className="h-px flex-1 bg-zinc-200 dark:bg-zinc-800" />
                                        {days.label(message.created_at)}
                                        <span className="h-px flex-1 bg-zinc-200 dark:bg-zinc-800" />
                                    </div>
                                ) : null}
                                {message.sender === 'system' || message.recalled ? (
                                    <p
                                        data-message={message.id}
                                        className="mt-3 self-center px-6 text-center text-xs text-zinc-500 dark:text-zinc-400"
                                    >
                                        {!message.recalled
                                            ? message.body
                                            : ownSide(message.sender) && message.sender !== 'bot'
                                              ? mine === 'visitor'
                                                  ? t('You recalled a message. Agents can still see what it said.')
                                                  : t('You recalled a message')
                                              : t('{name} recalled a message', {
                                                    name: message.sender === 'visitor' ? t('Visitor') : t('Agent'),
                                                })}
                                        {message.recalled && editsUrl ? (
                                            <>
                                                {' · '}
                                                <EditedMark
                                                    url={editsUrl(message)}
                                                    label={t('See what was said')}
                                                    recalled
                                                />
                                            </>
                                        ) : null}
                                    </p>
                                ) : (
                                    <Bubble
                                        message={message}
                                        own={ownSide(message.sender)}
                                        withPrevious={withPrevious}
                                        withNext={joined(message, all[i + 1])}
                                        fileUrl={fileUrl}
                                        time={days.time(message.created_at)}
                                        flash={flash === message.id}
                                        onShow={show}
                                        onQuote={
                                            onQuote
                                                ? () => {
                                                      setAwayAt(null);
                                                      toBottom();
                                                      onQuote({
                                                          id: message.id,
                                                          label: senderLabel(message.sender),
                                                          text:
                                                              message.translation ||
                                                              message.body ||
                                                              (message.attachment_name ?? ''),
                                                          image: message.attachment_type?.startsWith('image/')
                                                              ? fileUrl(message.id)
                                                              : undefined,
                                                      });
                                                  }
                                                : undefined
                                        }
                                        onRecall={recallFor(message)}
                                        onReact={reactFor(message)}
                                        onHide={() => void hide(message)}
                                        translate={translate}
                                        editsUrl={message.edited ? editsUrl?.(message) : undefined}
                                        editUrl={
                                            (message.body !== '' &&
                                                within(message, editMinutes) &&
                                                editUrl?.(message)) ||
                                            undefined
                                        }
                                        receipt={
                                            message.id === lastOwn?.id && readAt !== undefined
                                                ? readAt !== null && readAt >= message.created_at
                                                    ? t('Read')
                                                    : t('Sent')
                                                : undefined
                                        }
                                    />
                                )}
                            </Fragment>
                        );
                    })}
                    {showTyping ? (
                        <div className="mt-4 flex w-fit items-center gap-1 rounded-2xl rounded-bl-md border border-zinc-200 bg-white px-3.5 py-3 dark:border-zinc-800 dark:bg-zinc-900">
                            <span className="sr-only">{t('Typing…')}</span>
                            {[0, 150, 300].map((delay) => (
                                <span
                                    key={delay}
                                    aria-hidden
                                    className="size-1.5 animate-bounce rounded-full bg-zinc-400"
                                    style={{ animationDelay: `${delay}ms` }}
                                />
                            ))}
                        </div>
                    ) : null}
                </div>
            </div>
            {unseen > 0 ? (
                <button
                    type="button"
                    onClick={toBottom}
                    className="absolute bottom-3 left-1/2 flex -translate-x-1/2 items-center gap-1 rounded-full bg-zinc-900 px-3 py-1.5 text-xs font-medium text-white shadow-lg dark:bg-zinc-100 dark:text-zinc-900"
                >
                    <ArrowDown className="size-3" />
                    {t('{count} new messages', { count: unseen })}
                </button>
            ) : null}
        </div>
    );
}

/** Text with its web links clickable, opened in a new tab without telling the site where they came from. */
function Linked({ text }: { text: string }) {
    return linkParts(text).map((part, i) =>
        part.href ? (
            <a
                key={i}
                href={part.href}
                target="_blank"
                rel="noopener noreferrer nofollow"
                className="break-all underline underline-offset-2"
            >
                {part.text}
            </a>
        ) : (
            <Fragment key={i}>{part.text}</Fragment>
        ),
    );
}

function ReactPicker({ onReact }: { onReact: (emoji: string) => void }) {
    const t = useT();
    const [open, setOpen] = useState(false);
    return (
        <Popover open={open} onOpenChange={setOpen}>
            <PopoverTrigger asChild>
                <button type="button" aria-label={t('React')} title={t('React')} className={hoverAction}>
                    <Smile className="size-3.5" />
                </button>
            </PopoverTrigger>
            <PopoverContent className="flex w-auto gap-0.5 rounded-full p-1">
                {reactionEmojis.map((emoji) => (
                    <button
                        key={emoji}
                        type="button"
                        onClick={() => {
                            setOpen(false);
                            onReact(emoji);
                        }}
                        className="rounded-full p-1.5 text-lg leading-none transition-transform hover:scale-125 hover:bg-zinc-100 dark:hover:bg-zinc-800"
                    >
                        {emoji}
                    </button>
                ))}
            </PopoverContent>
        </Popover>
    );
}

// Touch screens never hover: there the same actions open on a long press (MessageMenu).
const hoverAction =
    'shrink-0 rounded-full p-1.5 text-zinc-400 opacity-0 pointer-coarse:hidden transition-opacity group-hover/bubble:opacity-100 data-[state=open]:opacity-100 hover:bg-zinc-200 hover:text-zinc-700 focus-visible:opacity-100 dark:hover:bg-zinc-800 dark:hover:text-zinc-200';

/** Whether text is folded in its bubble. Judged by length, not by measuring, so it holds before layout. */
const isLong = (text: string) => text.length > 300 || text.split('\n').length > 10;

/** One message; `withPrevious` and `withNext` say it sits in a block with its neighbours, which squares the corners it shares with them. */
function Bubble({
    message,
    own,
    withPrevious,
    withNext,
    fileUrl,
    time,
    flash,
    onShow,
    onQuote,
    onRecall,
    onReact,
    onHide,
    translate,
    editUrl,
    editsUrl,
    receipt,
}: {
    message: ChatMessage;
    own: boolean;
    onShow: (id: number) => void;
    onQuote?: () => void;
    onRecall?: () => void;
    onReact?: (emoji: string) => void;
    onHide: () => void;
    translate?: { url: (message: ChatMessage) => string; language: string };
    editUrl?: string;
    editsUrl?: string;
    withPrevious: boolean;
    withNext: boolean;
    time: string;
    flash: boolean;
    fileUrl: (messageId: number) => string;
    receipt?: string;
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const senderLabel = useSenderLabel();
    const [original, setOriginal] = useState(false);
    const [zoom, setZoom] = useState(false);
    const [editing, setEditing] = useState(false);
    const [info, setInfo] = useState(false);
    const copy = useCopy();
    const asked = useMessageTranslation(translate?.url(message) ?? '', message.body, translate?.language ?? '');
    const translation = asked.text || (own ? '' : message.translation);
    const translated = translation !== '';
    const shown = translated && !original ? translation : message.body;
    const long = isLong(shown);
    const menu: MessageAction[] = editing
        ? []
        : [
              ...(shown ? [{ label: t('Copy text'), icon: Copy, onSelect: () => void copy(shown) }] : []),
              ...(translate && message.body
                  ? [
                        {
                            label: t('Translate'),
                            icon: Languages,
                            onSelect: () => {
                                setOriginal(false);
                                void asked.run();
                            },
                        },
                    ]
                  : []),
              ...(onRecall
                  ? [{ label: t('Recall'), icon: MessageSquareX, onSelect: onRecall, destructive: true }]
                  : []),
              ...(editUrl ? [{ label: t('Edit'), icon: Pencil, onSelect: () => setEditing(true) }] : []),
              { label: t('Delete'), icon: Trash2, onSelect: onHide, destructive: true },
              ...(shown ? [{ label: t('Info'), icon: Info, onSelect: () => setInfo(true) }] : []),
          ];
    // On a long press there is no quote button beside the message, so the menu has it too.
    const touchMenu = onQuote && !editing ? [{ label: t('Quote'), icon: Undo2, onSelect: onQuote }, ...menu] : menu;
    const quoted = message.reply_to;
    const note = message.sender === 'note';
    const corners = own
        ? cn(withPrevious && 'rounded-tr-md', withNext && 'rounded-br-md')
        : cn(withPrevious && 'rounded-tl-md', withNext && 'rounded-bl-md');

    return (
        <div
            data-message={message.id}
            className={cn(
                'flex max-w-[75%] flex-col gap-1 rounded-2xl transition-shadow',
                own ? 'items-end self-end' : 'items-start self-start',
                withPrevious ? 'mt-0.5' : 'mt-4',
                flash && 'ring-2 ring-amber-400 ring-offset-4 dark:ring-offset-zinc-950',
            )}
        >
            {note && !withPrevious ? (
                <span className="text-[11px] font-medium text-amber-700 dark:text-amber-400">{t('Internal note')}</span>
            ) : null}
            {quoted ? (
                <button
                    type="button"
                    onClick={() => onShow(quoted.id)}
                    className="max-w-full rounded-lg border-l-2 border-zinc-400 bg-zinc-200/60 px-2.5 py-1 text-left text-xs text-zinc-600 hover:bg-zinc-200 dark:border-zinc-500 dark:bg-zinc-800 dark:text-zinc-300 dark:hover:bg-zinc-700"
                >
                    <span className="font-medium">{senderLabel(quoted.sender)}</span>
                    {quoted.attachment_type?.startsWith('image/') ? (
                        <img
                            src={fileUrl(quoted.id)}
                            alt={quoted.attachment_name ?? ''}
                            className="my-0.5 block size-12 rounded object-cover"
                        />
                    ) : null}
                    <span className="line-clamp-2">
                        {quoted.recalled ? t('Message recalled') : quoted.body || quoted.attachment_name}
                    </span>
                </button>
            ) : null}
            <div className={cn('group/bubble flex max-w-full items-center gap-1', own && 'flex-row-reverse')}>
                <MessageMenu
                    actions={touchMenu}
                    onReact={editing ? undefined : onReact}
                    align={own ? 'end' : 'start'}
                    className={cn('flex min-w-0 flex-col gap-1', own ? 'items-end' : 'items-start')}
                >
                    {message.attachment_name && message.attachment_type?.startsWith('image/') ? (
                        <button type="button" aria-label={t('Preview')} onClick={() => setZoom(true)}>
                            <img
                                src={fileUrl(message.id)}
                                alt={message.attachment_name}
                                // The bubble is 75% of the thread; a mouse also needs room for the three buttons beside it.
                                className="max-h-60 max-w-[min(15rem,75cqw-6rem)] cursor-zoom-in rounded-xl pointer-coarse:max-w-[min(15rem,75cqw)] border border-zinc-200 dark:border-zinc-800"
                            />
                        </button>
                    ) : message.attachment_name ? (
                        <FileCard message={message} href={message.attachment_type ? fileUrl(message.id) : null} />
                    ) : null}
                    {editing && editUrl ? (
                        <EditBody message={message} url={editUrl} onDone={() => setEditing(false)} />
                    ) : message.body !== '' ? (
                        <div
                            className={cn(
                                'min-w-0 rounded-2xl px-3.5 py-2 text-sm leading-relaxed break-words whitespace-pre-wrap',
                                corners,
                                note
                                    ? 'border border-amber-200 bg-amber-50 text-amber-950 dark:border-amber-900 dark:bg-amber-950 dark:text-amber-100'
                                    : own
                                      ? 'bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900'
                                      : 'border border-zinc-200 bg-white text-zinc-900 shadow-xs dark:border-zinc-800 dark:bg-zinc-900 dark:text-zinc-100',
                            )}
                        >
                            <div className={cn(long && 'line-clamp-10')}>
                                <Linked text={shown} />
                            </div>
                            {long ? (
                                <button
                                    type="button"
                                    onClick={() => setInfo(true)}
                                    className="mt-1 text-xs font-medium underline underline-offset-2 opacity-70 hover:opacity-100"
                                >
                                    {t('View full text')}
                                </button>
                            ) : null}
                        </div>
                    ) : null}
                </MessageMenu>
                {onReact ? <ReactPicker onReact={onReact} /> : null}
                {onQuote ? (
                    <button
                        type="button"
                        aria-label={t('Quote')}
                        title={t('Quote')}
                        onClick={onQuote}
                        className={hoverAction}
                    >
                        <Undo2 className="size-3.5" />
                    </button>
                ) : null}
                {menu.length > 0 ? <MoreMenu actions={menu} className={hoverAction} /> : null}
            </div>
            {message.reactions?.length ? (
                <div className="flex flex-wrap gap-1">
                    {message.reactions.map((r) => (
                        <button
                            key={r.emoji}
                            type="button"
                            disabled={!onReact}
                            onClick={() => onReact?.(r.emoji)}
                            className={cn(
                                'flex items-center gap-1 rounded-full border px-1.5 py-0.5 text-xs leading-none tabular-nums disabled:cursor-default',
                                r.mine
                                    ? 'border-sky-300 bg-sky-50 text-sky-800 dark:border-sky-700 dark:bg-sky-950 dark:text-sky-200'
                                    : 'border-zinc-200 bg-white text-zinc-600 dark:border-zinc-800 dark:bg-zinc-900 dark:text-zinc-300',
                            )}
                        >
                            <span>{r.emoji}</span>
                            {r.count > 1 ? <span>{r.count}</span> : null}
                        </button>
                    ))}
                </div>
            ) : null}
            {zoom ? (
                <ImageLightbox
                    image={{ url: fileUrl(message.id), name: message.attachment_name ?? undefined }}
                    downloadable
                    onClose={() => setZoom(false)}
                />
            ) : null}
            {info ? (
                <Dialog open onOpenChange={setInfo}>
                    <DialogContent className="flex max-h-[85vh] max-w-lg flex-col gap-3" aria-describedby={undefined}>
                        <DialogTitle>{senderLabel(message.sender)}</DialogTitle>
                        <p className="text-xs text-zinc-500 dark:text-zinc-400">{formatDateTime(message.created_at)}</p>
                        <div className="min-h-0 overflow-y-auto text-sm leading-relaxed break-words whitespace-pre-wrap">
                            <Linked text={shown} />
                        </div>
                        <div className="flex justify-end gap-2">
                            <Button type="button" variant="outline" onClick={() => void copy(shown)}>
                                {t('Copy text')}
                            </Button>
                            <Button type="button" onClick={() => setInfo(false)}>
                                {t('Close')}
                            </Button>
                        </div>
                    </DialogContent>
                </Dialog>
            ) : null}
            {translated || asked.busy || message.edited || !withNext ? (
                <div className="flex items-center gap-1.5 px-1 text-[11px] text-zinc-400 dark:text-zinc-500">
                    {!withNext ? <span title={formatDateTime(message.created_at)}>{time}</span> : null}
                    {message.edited ? <EditedMark url={editsUrl} label={t('(edited)')} /> : null}
                    {receipt ? <span>· {receipt}</span> : null}
                    {translated ? (
                        <button
                            type="button"
                            className="hover:text-zinc-700 dark:hover:text-zinc-300"
                            onClick={() => setOriginal(!original)}
                        >
                            {original ? t('Show translation') : t('Show original')}
                        </button>
                    ) : null}
                    {asked.busy ? <span>{t('Translating…')}</span> : null}
                    {asked.language && translate ? (
                        <LanguagePicker
                            language={asked.language}
                            ownLanguage={translate.language}
                            disabled={asked.busy}
                            onPick={(language) => {
                                setOriginal(false);
                                void asked.run(language);
                            }}
                        />
                    ) : null}
                </div>
            ) : null}
        </div>
    );
}

type MessageEdit = { id: number; body: string; created_at: string };

/**
 * `label`, opening the message's earlier words, oldest first, when `url` lists them. A recalled message's last
 * version is what it said when recalled.
 */
function EditedMark({ url, label, recalled = false }: { url?: string; label: string; recalled?: boolean }) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const [edits, setEdits] = useState<MessageEdit[] | null>(null);
    if (!url) return <span>{label}</span>;

    return (
        <Popover
            onOpenChange={(open) => {
                if (open) void requestJSON<{ edits: MessageEdit[] }>(url).then((res) => setEdits(res?.edits ?? []));
            }}
        >
            <PopoverTrigger asChild>
                <button
                    type="button"
                    className="underline decoration-dotted underline-offset-2 hover:text-zinc-700 dark:hover:text-zinc-300"
                >
                    {label}
                </button>
            </PopoverTrigger>
            <PopoverContent align="end" className="w-80 p-3 text-sm">
                <p className="mb-2 text-xs font-medium text-zinc-500 dark:text-zinc-400">{t('Earlier versions')}</p>
                {edits === null ? (
                    <p className="text-xs text-zinc-500">{t('Loading…')}</p>
                ) : (
                    <ol className="flex max-h-64 flex-col gap-2 overflow-y-auto">
                        {edits.map((edit, i) => (
                            <li key={edit.id} className="rounded-md bg-zinc-100 px-2.5 py-1.5 dark:bg-zinc-800">
                                <span className="block break-words whitespace-pre-wrap">{edit.body}</span>
                                <span className="text-[11px] text-zinc-500 dark:text-zinc-400">
                                    {i === 0 ? `${t('Original')} · ` : ''}
                                    {recalled && i === edits.length - 1
                                        ? t('Recalled {time}', { time: formatDateTime(edit.created_at) })
                                        : t('Changed {time}', { time: formatDateTime(edit.created_at) })}
                                </span>
                            </li>
                        ))}
                    </ol>
                )}
            </PopoverContent>
        </Popover>
    );
}

/** The reader's own message, its words in a box to change: Enter saves, Escape leaves it as it was. */
function EditBody({ message, url, onDone }: { message: ChatMessage; url: string; onDone: () => void }) {
    const t = useT();
    const form = useForm({ body: message.body });
    const box = useRef<HTMLFormElement>(null);

    // A block body: Chrome's scrollIntoView returns a promise, which React would take for a clean-up.
    useEffect(() => {
        box.current?.scrollIntoView({ block: 'nearest' });
    }, []);

    function save(e?: FormEvent) {
        e?.preventDefault();
        if (form.data.body.trim() === '' || form.processing) return;
        form.put(url, { preserveScroll: true, preserveState: true, onSuccess: onDone });
    }

    return (
        <form ref={box} onSubmit={save} className="flex w-80 max-w-full flex-col gap-1.5">
            <Textarea
                autoFocus
                aria-label={t('Message')}
                rows={3}
                maxLength={2000}
                value={form.data.body}
                onChange={(e) => form.setData('body', e.target.value)}
                onKeyDown={(e) => {
                    if (e.key === 'Escape') onDone();
                    if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) save(e);
                }}
            />
            <FieldError message={form.errors.body} />
            <div className="flex justify-end gap-1.5">
                <Button type="button" size="sm" variant="ghost" onClick={onDone}>
                    {t('Cancel')}
                </Button>
                <Button type="submit" size="sm" disabled={form.processing || form.data.body.trim() === ''}>
                    {t('Save')}
                </Button>
            </div>
        </form>
    );
}

/** A file sent in the chat: a link to download it, or its name struck through once it was deleted (`href` null). */
function FileCard({ message, href }: { message: ChatMessage; href: string | null }) {
    const t = useT();
    const body = (
        <>
            <span className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-zinc-100 dark:bg-zinc-800">
                <FileText className="size-4" />
            </span>
            <span className="min-w-0">
                <span className={cn('block truncate font-medium', !href && 'line-through')}>
                    {message.attachment_name}
                </span>
                <span className="text-xs text-zinc-500 dark:text-zinc-400">{href ? t('Download') : t('Deleted')}</span>
            </span>
        </>
    );
    const style =
        'flex max-w-full items-center gap-3 rounded-xl border border-zinc-200 bg-white px-3 py-2 text-sm dark:border-zinc-800 dark:bg-zinc-900';
    return href ? (
        <a href={href} className={cn(style, 'hover:bg-zinc-50 dark:hover:bg-zinc-800')}>
            {body}
        </a>
    ) : (
        <span className={cn(style, 'text-zinc-500 dark:text-zinc-400')}>{body}</span>
    );
}

/**
 * The foot of a chat that ended: the reader rates it once at rateUrl (stars and an optional comment), then may
 * start another.
 */
export function ChatEnded({ rateUrl, rating, onNew }: { rateUrl: string; rating: number | null; onNew: () => void }) {
    const t = useT();
    const form = useForm({ rating: 0, comment: '' });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post(rateUrl, { preserveScroll: true });
    }

    return (
        <div className="space-y-3 text-sm">
            {rating === null ? (
                <form className="space-y-2" onSubmit={submit}>
                    <p>{t('How did we do?')}</p>
                    <div className="flex gap-1" role="radiogroup" aria-label={t('Rating')}>
                        {[1, 2, 3, 4, 5].map((n) => (
                            <button
                                key={n}
                                type="button"
                                role="radio"
                                aria-checked={form.data.rating === n}
                                aria-label={t('{count} stars', { count: n })}
                                onClick={() => form.setData('rating', n)}
                            >
                                <Star
                                    className={cn('size-6 text-amber-400', n <= form.data.rating && 'fill-current')}
                                />
                            </button>
                        ))}
                    </div>
                    <Textarea
                        aria-label={t('Comment')}
                        placeholder={t('Comment (optional)')}
                        rows={2}
                        maxLength={1000}
                        value={form.data.comment}
                        onChange={(e) => form.setData('comment', e.target.value)}
                    />
                    <FieldError message={form.errors.rating ?? form.errors.comment} />
                    <Button size="sm" disabled={form.processing || form.data.rating === 0}>
                        {t('Send rating')}
                    </Button>
                </form>
            ) : (
                <p className="text-zinc-500 dark:text-zinc-400">{t('Thanks for your feedback.')}</p>
            )}
            <div className="flex items-center justify-between gap-2">
                <span className="text-zinc-500 dark:text-zinc-400">{t('This chat has ended.')}</span>
                <Button variant="outline" onClick={onNew}>
                    {t('Start a new chat')}
                </Button>
            </div>
        </div>
    );
}

/** Shown before a chat starts outside business hours. */
export function OfflineNotice() {
    const t = useT();
    return (
        <p className="rounded-md border border-amber-300 bg-amber-50 px-3 py-2 text-sm text-amber-950 dark:border-amber-800 dark:bg-amber-950 dark:text-amber-100">
            {t("We're away right now. Leave a message and we'll reply when we're back.")}
        </p>
    );
}
