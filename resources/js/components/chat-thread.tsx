import { useForm } from '@inertiajs/react';
import { ImagePlus, MessageSquareText, Smile, X } from 'lucide-react';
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
    created_at: string;
};

export type QuickReply = { id: number; title: string; body: string };

/**
 * Messages oldest first; `mine` is the sender shown on the right. A translation, when there is one, is shown with
 * the original a click away. `fileUrl` is where the reader's page serves a message's image.
 */
export function ChatThread({
    messages,
    mine,
    fileUrl,
}: {
    messages: ChatMessage[];
    mine: string;
    fileUrl: (messageId: number) => string;
}) {
    const end = useRef<HTMLDivElement>(null);
    const last = messages.at(-1)?.id;

    useEffect(() => {
        end.current?.scrollIntoView({ block: 'end' });
    }, [last]);

    return (
        <div className="flex flex-col gap-3">
            {messages.map((message) => (
                <Bubble key={message.id} message={message} own={message.sender === mine} fileUrl={fileUrl} />
            ))}
            <div ref={end} />
        </div>
    );
}

function Bubble({
    message,
    own,
    fileUrl,
}: {
    message: ChatMessage;
    own: boolean;
    fileUrl: (messageId: number) => string;
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const [original, setOriginal] = useState(false);
    const translated = !own && message.translation !== '';

    return (
        <div className={cn('flex max-w-[80%] flex-col gap-1', own ? 'items-end self-end' : 'items-start self-start')}>
            {message.attachment_name ? (
                <a href={fileUrl(message.id)} target="_blank" rel="noreferrer">
                    <img
                        src={fileUrl(message.id)}
                        alt={message.attachment_name}
                        className="max-h-60 rounded-lg border border-zinc-200 dark:border-zinc-800"
                    />
                </a>
            ) : null}
            {message.body !== '' ? (
                <div
                    className={cn(
                        'rounded-lg px-3 py-2 text-sm break-words whitespace-pre-wrap',
                        own
                            ? 'bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900'
                            : 'bg-zinc-100 dark:bg-zinc-800',
                    )}
                >
                    {translated && !original ? message.translation : message.body}
                </div>
            ) : null}
            <div className="flex gap-2 text-xs text-zinc-500 dark:text-zinc-400">
                <span>{formatDateTime(message.created_at)}</span>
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

/**
 * A message box that posts `body` and an optional image `file` to url. Enter sends, Shift+Enter starts a new line,
 * a pasted image is attached, and with `quickReplies` a leading "/" looks one up by title.
 */
export function ChatReply({
    url,
    disabled,
    quickReplies,
}: {
    url: string;
    disabled?: boolean;
    quickReplies?: QuickReply[];
}) {
    const t = useT();
    const form = useForm<{ body: string; file: File | null }>({ body: '', file: null });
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
                form.reset();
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
                    onChange={(e) => form.setData('body', e.target.value)}
                    onKeyDown={onKeyDown}
                    onPaste={onPaste}
                />
            </div>
            <FieldError message={form.errors.body ?? form.errors.file} />
            {form.data.file ? (
                <div className="flex items-center gap-2 text-sm text-zinc-600 dark:text-zinc-300">
                    <ImagePlus className="size-4" />
                    <span className="truncate">{form.data.file.name}</span>
                    <button
                        type="button"
                        aria-label={t('Remove image')}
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
                        aria-label={t('Attach an image')}
                        disabled={disabled}
                        onClick={() => picker.current?.click()}
                    >
                        <ImagePlus className="size-4" />
                    </Button>
                    <input
                        ref={picker}
                        type="file"
                        accept={imageTypes}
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
                <Button disabled={disabled || form.processing || empty}>{t('Send')}</Button>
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
