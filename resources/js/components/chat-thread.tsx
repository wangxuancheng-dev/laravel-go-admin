import { useForm } from '@inertiajs/react';
import { MessageSquareText, Paperclip, Smile, Star, X } from 'lucide-react';
import {
    useEffect,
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

/**
 * Messages oldest first; `mine` is the sender shown on the right, with the canned lines agents send (`bot`) on
 * their side. A translation, when there is one, is shown with the original a click away. `fileUrl` is where the
 * reader's page serves a message's file. `readAt` is when the other side last read the chat, marking the
 * reader's latest message read; `typing` shows the other side typing.
 */
export function ChatThread({
    messages,
    mine,
    fileUrl,
    readAt,
    typing,
}: {
    messages: ChatMessage[];
    mine: string;
    fileUrl: (messageId: number) => string;
    readAt?: string | null;
    typing?: boolean;
}) {
    const t = useT();
    const end = useRef<HTMLDivElement>(null);
    const last = messages.at(-1)?.id;
    const ownSide = (sender: string) => sender === mine || sender === 'note' || (mine === 'agent' && sender === 'bot');
    const lastOwn = messages.findLast((m) => m.sender === mine);

    useEffect(() => {
        end.current?.scrollIntoView({ block: 'end' });
    }, [last, typing]);

    return (
        <div className="flex flex-col gap-3">
            {messages.map((message) =>
                message.sender === 'system' ? (
                    <p key={message.id} className="self-center text-center text-xs text-zinc-500 dark:text-zinc-400">
                        {message.body}
                    </p>
                ) : (
                    <Bubble
                        key={message.id}
                        message={message}
                        own={ownSide(message.sender)}
                        fileUrl={fileUrl}
                        receipt={
                            message.id === lastOwn?.id && readAt !== undefined
                                ? readAt !== null && readAt >= message.created_at
                                    ? t('Read')
                                    : t('Sent')
                                : undefined
                        }
                    />
                ),
            )}
            {typing ? <p className="text-xs text-zinc-500 dark:text-zinc-400">{t('Typing…')}</p> : null}
            <div ref={end} />
        </div>
    );
}

function Bubble({
    message,
    own,
    fileUrl,
    receipt,
}: {
    message: ChatMessage;
    own: boolean;
    fileUrl: (messageId: number) => string;
    receipt?: string;
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const [original, setOriginal] = useState(false);
    const translated = !own && message.translation !== '';
    const note = message.sender === 'note';

    return (
        <div className={cn('flex max-w-[80%] flex-col gap-1', own ? 'items-end self-end' : 'items-start self-start')}>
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
                <span>{formatDateTime(message.created_at)}</span>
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
