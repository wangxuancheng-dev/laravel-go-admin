import { useForm } from '@inertiajs/react';
import { ArrowDown, MessageSquareText, Paperclip, Smile, Star, X } from 'lucide-react';
import {
    Fragment,
    useEffect,
    useEffectEvent,
    useLayoutEffect,
    useRef,
    useState,
    type ClipboardEvent,
    type FormEvent,
    type KeyboardEvent,
    type ReactNode,
} from 'react';

import { FieldError } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { Textarea } from '@/components/ui/textarea';
import { useChatDays, useChatHistory } from '@/lib/chat-history';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';

export type ChatMessage = {
    id: number;
    sender: string;
    body: string;
    translation: string;
    attachment_name: string | null;
    attachment_type: string | null;
    created_at: string;
};

export type QuickReply = { id: number; title: string; body: string };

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
    className?: string;
}) {
    const t = useT();
    const days = useChatDays();
    const { all, more, loading, loadOlder, loadUntil } = useChatHistory(messages, hasOlder, historyUrl);
    const box = useRef<HTMLDivElement>(null);
    // The box's height before earlier messages were added above, to keep the reader's place.
    const heightBefore = useRef<number | null>(null);
    // The latest message when the reader scrolled up from the bottom; null while they're at it.
    const [awayAt, setAwayAt] = useState<number | null>(null);
    const [flash, setFlash] = useState<number | null>(null);
    const last = all.at(-1);
    const ownSide = (sender: string) => sender === mine || sender === 'note' || (mine === 'agent' && sender === 'bot');
    const lastOwn = all.findLast((m) => m.sender === mine);
    const unseen = awayAt === null ? 0 : all.filter((m) => m.id > awayAt && !ownSide(m.sender)).length;

    function toBottom() {
        if (box.current) box.current.scrollTop = box.current.scrollHeight;
    }

    // Only a new message or the typing line moves the reader, not their scrolling away.
    const follow = useEffectEvent(() => {
        if (awayAt === null || last?.sender === mine) toBottom();
    });
    useLayoutEffect(() => follow(), [last?.id, typing]);

    useLayoutEffect(() => {
        const el = box.current;
        if (el && heightBefore.current !== null) {
            el.scrollTop += el.scrollHeight - heightBefore.current;
            heightBefore.current = null;
        }
    }, [all[0]?.id]);

    const goTo = useEffectEvent((id: number) => void loadUntil(id).then(() => setFlash(id)));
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

    return (
        <div className={cn('relative min-h-0', className)}>
            <div ref={box} onScroll={onScroll} className="relative h-full overflow-y-auto overscroll-contain pr-1">
                <div className="flex flex-col gap-3 py-2">
                    {more ? (
                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            className="self-center"
                            disabled={loading}
                            onClick={() => loadOlder(() => (heightBefore.current = box.current?.scrollHeight ?? null))}
                        >
                            {loading ? t('Loading…') : t('Load earlier messages')}
                        </Button>
                    ) : null}
                    {all.map((message, i) => (
                        <Fragment key={message.id}>
                            {i === 0 || days.dayOf(all[i - 1].created_at) !== days.dayOf(message.created_at) ? (
                                <p className="self-center rounded-full bg-zinc-100 px-3 py-0.5 text-xs text-zinc-500 dark:bg-zinc-800 dark:text-zinc-400">
                                    {days.label(message.created_at)}
                                </p>
                            ) : null}
                            {message.sender === 'system' ? (
                                <p
                                    data-message={message.id}
                                    className="self-center text-center text-xs text-zinc-500 dark:text-zinc-400"
                                >
                                    {message.body}
                                </p>
                            ) : (
                                <Bubble
                                    message={message}
                                    own={ownSide(message.sender)}
                                    fileUrl={fileUrl}
                                    time={days.time(message.created_at)}
                                    flash={flash === message.id}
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
                    ))}
                    {typing ? <p className="text-xs text-zinc-500 dark:text-zinc-400">{t('Typing…')}</p> : null}
                </div>
            </div>
            {unseen > 0 ? (
                <button
                    type="button"
                    onClick={toBottom}
                    className="absolute bottom-3 left-1/2 flex -translate-x-1/2 items-center gap-1 rounded-full bg-zinc-900 px-3 py-1 text-xs text-white shadow-md dark:bg-zinc-100 dark:text-zinc-900"
                >
                    <ArrowDown className="size-3" />
                    {t('{count} new messages', { count: unseen })}
                </button>
            ) : null}
        </div>
    );
}

function Bubble({
    message,
    own,
    fileUrl,
    time,
    flash,
    receipt,
}: {
    message: ChatMessage;
    own: boolean;
    time: string;
    flash: boolean;
    fileUrl: (messageId: number) => string;
    receipt?: string;
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const [original, setOriginal] = useState(false);
    const translated = !own && message.translation !== '';
    const note = message.sender === 'note';

    return (
        <div
            data-message={message.id}
            className={cn(
                'flex max-w-[80%] flex-col gap-1 rounded-lg transition-shadow',
                own ? 'items-end self-end' : 'items-start self-start',
                flash && 'ring-2 ring-amber-400 ring-offset-4 dark:ring-offset-zinc-950',
            )}
        >
            {message.attachment_name && message.attachment_type?.startsWith('image/') ? (
                <a href={fileUrl(message.id)} target="_blank" rel="noreferrer">
                    <img
                        src={fileUrl(message.id)}
                        alt={message.attachment_name}
                        className="max-h-60 rounded-lg border border-zinc-200 dark:border-zinc-800"
                    />
                </a>
            ) : message.attachment_name && !message.attachment_type ? (
                <span className="flex items-center gap-2 rounded-lg border border-dashed border-zinc-200 px-3 py-2 text-sm text-zinc-500 dark:border-zinc-800 dark:text-zinc-400">
                    <Paperclip className="size-4 shrink-0" />
                    <span className="truncate line-through">{message.attachment_name}</span>
                    {t('Deleted')}
                </span>
            ) : message.attachment_name ? (
                <a
                    href={fileUrl(message.id)}
                    className="flex items-center gap-2 rounded-lg border border-zinc-200 px-3 py-2 text-sm hover:bg-zinc-50 dark:border-zinc-800 dark:hover:bg-zinc-900"
                >
                    <Paperclip className="size-4 shrink-0" />
                    <span className="truncate">{message.attachment_name}</span>
                </a>
            ) : null}
            {message.body !== '' ? (
                <div
                    className={cn(
                        'rounded-lg px-3 py-2 text-sm break-words whitespace-pre-wrap',
                        note
                            ? 'border border-amber-300 bg-amber-50 text-amber-950 dark:border-amber-800 dark:bg-amber-950 dark:text-amber-100'
                            : own
                              ? 'bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900'
                              : 'bg-zinc-100 dark:bg-zinc-800',
                    )}
                >
                    {translated && !original ? message.translation : message.body}
                </div>
            ) : null}
            <div className="flex gap-2 text-xs text-zinc-500 dark:text-zinc-400">
                {note ? <span>{t('Internal note')}</span> : null}
                <span title={formatDateTime(message.created_at)}>{time}</span>
                {receipt ? <span>{receipt}</span> : null}
                {translated ? (
                    <button type="button" className="underline" onClick={() => setOriginal(!original)}>
                        {original ? t('Show translation') : t('Show original')}
                    </button>
                ) : null}
            </div>
        </div>
    );
}

const emojis = [
    '😀', '😁', '😂', '🤣', '😊', '😍', '😘', '😎', '🤔', '😅', '😢', '😭',
    '😡', '😱', '😴', '🙄', '😉', '🥰', '🤗', '🙏', '👍', '👎', '👌', '👏',
    '🙌', '💪', '🤝', '👋', '✌️', '❤️', '💔', '🔥', '🎉', '✨', '⭐', '✅',
    '❌', '⚠️', '❓', '💡', '📦', '💰', '📷', '📞', '⏰', '🚀', '🌹', '☕',
]; // prettier-ignore

const imageTypes = 'image/png,image/jpeg,image/gif,image/webp';
const fileTypes = `${imageTypes},.pdf,.doc,.docx,.xls,.xlsx,.ppt,.pptx,.txt,.csv,.zip`;

/**
 * A message box that posts `body` and an optional `file` to url. Enter sends, Shift+Enter starts a new line,
 * a pasted image is attached, and with `quickReplies` a leading "/" looks one up by title. `notes` offers to send
 * an internal note agents alone see ("only" when the reader may not reply).
 */
export function ChatReply({
    url,
    disabled,
    quickReplies,
    notes,
    onTyping,
}: {
    url: string;
    disabled?: boolean;
    quickReplies?: QuickReply[];
    notes?: 'toggle' | 'only';
    /** Called as the reader types a message (not a note). */
    onTyping?: () => void;
}) {
    const t = useT();
    const form = useForm<{ body: string; file: File | null; note: boolean }>({
        body: '',
        file: null,
        note: notes === 'only',
    });
    const box = useRef<HTMLTextAreaElement>(null);
    const picker = useRef<HTMLInputElement>(null);
    const empty = form.data.body.trim() === '' && form.data.file === null;
    const search = form.data.body.startsWith('/') ? form.data.body.slice(1).toLowerCase() : null;
    const matches =
        search === null ? [] : (quickReplies ?? []).filter((r) => r.title.toLowerCase().includes(search)).slice(0, 6);

    function submit(event?: FormEvent) {
        event?.preventDefault();
        if (empty || form.processing) return;
        form.post(url, {
            preserveScroll: true,
            forceFormData: form.data.file !== null,
            onSuccess: () => {
                form.reset('body', 'file');
                if (picker.current) picker.current.value = '';
            },
        });
    }

    function onKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
        if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
            event.preventDefault();
            if (matches.length > 0) form.setData('body', matches[0].body);
            else submit();
        }
    }

    function onPaste(event: ClipboardEvent<HTMLTextAreaElement>) {
        const image = Array.from(event.clipboardData.files).find((f) => imageTypes.includes(f.type));
        if (image) {
            event.preventDefault();
            form.setData('file', image);
        }
    }

    function insert(text: string) {
        const el = box.current;
        const at = el?.selectionStart ?? form.data.body.length;
        const end = el?.selectionEnd ?? at;
        form.setData('body', form.data.body.slice(0, at) + text + form.data.body.slice(end));
        requestAnimationFrame(() => {
            el?.focus();
            el?.setSelectionRange(at + text.length, at + text.length);
        });
    }

    return (
        <form className="space-y-2" onSubmit={submit}>
            <div className="relative">
                {matches.length > 0 ? (
                    <ul className="absolute bottom-full z-10 mb-1 w-full overflow-hidden rounded-md border border-zinc-200 bg-white shadow-md dark:border-zinc-800 dark:bg-zinc-950">
                        {matches.map((reply) => (
                            <li key={reply.id}>
                                <button
                                    type="button"
                                    className="block w-full px-3 py-2 text-left text-sm hover:bg-zinc-50 dark:hover:bg-zinc-900"
                                    onClick={() => form.setData('body', reply.body)}
                                >
                                    <span className="font-medium">{reply.title}</span>
                                    <span className="ml-2 text-zinc-500 dark:text-zinc-400">{reply.body}</span>
                                </button>
                            </li>
                        ))}
                    </ul>
                ) : null}
                <Textarea
                    ref={box}
                    aria-label={t('Message')}
                    rows={3}
                    maxLength={2000}
                    disabled={disabled}
                    value={form.data.body}
                    onChange={(e) => {
                        form.setData('body', e.target.value);
                        if (!form.data.note) onTyping?.();
                    }}
                    onKeyDown={onKeyDown}
                    onPaste={onPaste}
                />
            </div>
            <FieldError message={form.errors.body ?? form.errors.file} />
            {form.data.file ? (
                <div className="flex items-center gap-2 text-sm text-zinc-600 dark:text-zinc-300">
                    <Paperclip className="size-4" />
                    <span className="truncate">{form.data.file.name}</span>
                    <button
                        type="button"
                        aria-label={t('Remove file')}
                        onClick={() => {
                            form.setData('file', null);
                            if (picker.current) picker.current.value = '';
                        }}
                    >
                        <X className="size-4" />
                    </button>
                </div>
            ) : null}
            <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-1">
                    <ToolPopover icon={<Smile className="size-4" />} label={t('Emoji')} disabled={disabled}>
                        <div className="grid grid-cols-8 gap-1">
                            {emojis.map((emoji) => (
                                <button
                                    key={emoji}
                                    type="button"
                                    className="rounded p-1 text-lg hover:bg-zinc-100 dark:hover:bg-zinc-800"
                                    onClick={() => insert(emoji)}
                                >
                                    {emoji}
                                </button>
                            ))}
                        </div>
                    </ToolPopover>
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        aria-label={t('Attach a file')}
                        disabled={disabled}
                        onClick={() => picker.current?.click()}
                    >
                        <Paperclip className="size-4" />
                    </Button>
                    <input
                        ref={picker}
                        type="file"
                        accept={fileTypes}
                        className="hidden"
                        onChange={(e) => form.setData('file', e.target.files?.[0] ?? null)}
                    />
                    {quickReplies && quickReplies.length > 0 ? (
                        <ToolPopover
                            icon={<MessageSquareText className="size-4" />}
                            label={t('Quick replies')}
                            disabled={disabled}
                        >
                            <ul className="max-h-64 overflow-y-auto">
                                {quickReplies.map((reply) => (
                                    <li key={reply.id}>
                                        <button
                                            type="button"
                                            className="block w-full rounded px-2 py-1.5 text-left text-sm hover:bg-zinc-100 dark:hover:bg-zinc-800"
                                            onClick={() => insert(reply.body)}
                                        >
                                            {reply.title}
                                        </button>
                                    </li>
                                ))}
                            </ul>
                        </ToolPopover>
                    ) : null}
                </div>
                <div className="flex items-center gap-3">
                    {notes === 'toggle' ? (
                        <label className="flex items-center gap-2 text-sm">
                            <Checkbox
                                checked={form.data.note}
                                onCheckedChange={(note) => form.setData('note', note === true)}
                            />
                            {t('Internal note')}
                        </label>
                    ) : null}
                    <Button disabled={disabled || form.processing || empty}>
                        {form.data.note ? t('Add note') : t('Send')}
                    </Button>
                </div>
            </div>
        </form>
    );
}

function ToolPopover({
    icon,
    label,
    disabled,
    children,
}: {
    icon: ReactNode;
    label: string;
    disabled?: boolean;
    children: ReactNode;
}) {
    return (
        <Popover>
            <PopoverTrigger asChild>
                <Button type="button" variant="ghost" size="icon" aria-label={label} disabled={disabled}>
                    {icon}
                </Button>
            </PopoverTrigger>
            <PopoverContent align="start" className="w-72 p-2">
                {children}
            </PopoverContent>
        </Popover>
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
        <div className="space-y-4 border-t border-zinc-200 pt-4 text-sm dark:border-zinc-800">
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
