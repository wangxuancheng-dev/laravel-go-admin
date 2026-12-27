import { useForm } from '@inertiajs/react';
import { Languages, MessageSquareText, Paperclip, RotateCw, SendHorizontal, Smile, X } from 'lucide-react';
import {
    useEffect,
    useRef,
    useState,
    type ClipboardEvent,
    type DragEvent,
    type FormEvent,
    type KeyboardEvent,
    type ReactNode,
} from 'react';

import { ReplyTranslationBox, useReplyTranslation } from '@/components/chat-translate';
import { FieldError } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import type { Quoting } from '@/components/chat-thread';
import { Textarea } from '@/components/ui/textarea';
import { useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';

export type QuickReply = { id: number; title: string; body: string };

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
 * a pasted image or a dropped file is attached, and with `quickReplies` a leading "/" looks one up by title. `notes` offers to send
 * an internal note agents alone see ("only" when the reader may not reply).
 */
export function ChatReply({
    url,
    disabled,
    quickReplies,
    notes,
    onTyping,
    quote,
    onClearQuote,
    translate,
}: {
    url: string;
    disabled?: boolean;
    quickReplies?: QuickReply[];
    notes?: 'toggle' | 'only';
    /** Called as the reader types a message (not a note). */
    onTyping?: () => void;
    /** The message the reply quotes, with a way to drop it. */
    quote?: Quoting | null;
    onClearQuote?: () => void;
    /** Where a reply is translated before it is sent, and the visitor's language, when the reader may. */
    translate?: { url: string; language: string };
}) {
    const t = useT();
    const form = useForm<{ body: string; file: File | null; note: boolean }>({
        body: '',
        file: null,
        note: notes === 'only',
    });
    const box = useRef<HTMLTextAreaElement>(null);
    const [dragging, setDragging] = useState(false);
    // The message stays in the box when it doesn't go through, so trying again is one click.
    const [failed, setFailed] = useState(false);
    const quoteId = quote?.id;

    useEffect(() => {
        if (quoteId) box.current?.focus();
    }, [quoteId]);
    const picker = useRef<HTMLInputElement>(null);
    const empty = form.data.body.trim() === '' && form.data.file === null;
    const translation = useReplyTranslation(translate?.url ?? '', form.data.body, translate?.language ?? '');
    const translated = form.data.note || form.data.body.trim() === '' ? null : translation.draft;
    // A translation that no longer matches the reply never goes out with it.
    const unsendable = empty || (translated !== null && (translation.stale || translation.busy));
    const search = form.data.body.startsWith('/') ? form.data.body.slice(1).toLowerCase() : null;
    const matches =
        search === null ? [] : (quickReplies ?? []).filter((r) => r.title.toLowerCase().includes(search)).slice(0, 6);

    function submit(event?: FormEvent) {
        event?.preventDefault();
        if (unsendable || form.processing) return;
        setFailed(false);
        form.transform((data) => ({
            ...data,
            reply_to: quote?.id ?? 0,
            ...(translated ? { translation: translated.text, language: translated.language } : {}),
        }));
        form.post(url, {
            preserveScroll: true,
            forceFormData: form.data.file !== null,
            onNetworkError: () => {
                setFailed(true);
                return false;
            },
            onHttpException: (response) => {
                if (response.status < 500) return;
                setFailed(true);
                return false;
            },
            onSuccess: () => {
                onClearQuote?.();
                form.reset('body', 'file');
                translation.setDraft(null);
                if (picker.current) picker.current.value = '';
            },
        });
    }

    function onKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
        if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
            event.preventDefault();
            if (matches.length > 0 && event.currentTarget === box.current) form.setData('body', matches[0].body);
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

    function onDragOver(event: DragEvent<HTMLDivElement>) {
        if (disabled || !event.dataTransfer.types.includes('Files')) return;
        event.preventDefault();
        setDragging(true);
    }

    function onDrop(event: DragEvent<HTMLDivElement>) {
        setDragging(false);
        const file = event.dataTransfer.files[0];
        if (disabled || !file) return;
        event.preventDefault();
        form.setData('file', file);
        box.current?.focus();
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
        <form onSubmit={submit}>
            <div
                onDragOver={onDragOver}
                onDragLeave={(e) => !e.currentTarget.contains(e.relatedTarget as Node | null) && setDragging(false)}
                onDrop={onDrop}
                className={cn(
                    'relative rounded-xl border bg-white shadow-xs transition-colors focus-within:border-zinc-400 dark:bg-zinc-950 dark:focus-within:border-zinc-600',
                    dragging && 'ring-2 ring-zinc-400 dark:ring-zinc-500',
                    failed
                        ? 'border-red-400 focus-within:border-red-400 dark:border-red-800 dark:focus-within:border-red-800'
                        : form.data.note
                          ? 'border-amber-300 bg-amber-50/60 dark:border-amber-800 dark:bg-amber-950/40'
                          : 'border-zinc-200 dark:border-zinc-800',
                )}
            >
                {matches.length > 0 ? (
                    <ul className="absolute bottom-full z-10 mb-2 w-full overflow-hidden rounded-lg border border-zinc-200 bg-white shadow-lg dark:border-zinc-800 dark:bg-zinc-950">
                        {matches.map((reply) => (
                            <li key={reply.id}>
                                <button
                                    type="button"
                                    className="block w-full truncate px-3 py-2 text-left text-sm hover:bg-zinc-50 dark:hover:bg-zinc-900"
                                    onClick={() => form.setData('body', reply.body)}
                                >
                                    <span className="font-medium">{reply.title}</span>
                                    <span className="ml-2 text-zinc-500 dark:text-zinc-400">{reply.body}</span>
                                </button>
                            </li>
                        ))}
                    </ul>
                ) : null}
                {notes ? (
                    <div className="flex gap-1 px-2 pt-2 text-xs font-medium">
                        {notes === 'toggle' ? (
                            <ModeTab active={!form.data.note} onClick={() => form.setData('note', false)}>
                                {t('Reply')}
                            </ModeTab>
                        ) : null}
                        <ModeTab active={form.data.note} onClick={() => form.setData('note', true)}>
                            {t('Internal note')}
                        </ModeTab>
                    </div>
                ) : null}
                {quote ? (
                    <div className="mx-3 mt-2 flex items-center gap-2 rounded-md border-l-2 border-zinc-400 bg-zinc-100 px-2.5 py-1.5 text-xs dark:border-zinc-500 dark:bg-zinc-800">
                        {quote.image ? (
                            <img src={quote.image} alt="" className="size-9 shrink-0 rounded object-cover" />
                        ) : null}
                        <span className="min-w-0 flex-1">
                            <span className="block font-medium text-zinc-700 dark:text-zinc-200">
                                {t('Replying to {name}', { name: quote.label })}
                            </span>
                            <span className="block truncate text-zinc-500 dark:text-zinc-400">{quote.text}</span>
                        </span>
                        <button
                            type="button"
                            aria-label={t('Cancel quote')}
                            className="rounded p-0.5 text-zinc-500 hover:bg-zinc-200 dark:hover:bg-zinc-700"
                            onClick={onClearQuote}
                        >
                            <X className="size-3.5" />
                        </button>
                    </div>
                ) : null}
                {form.data.file ? (
                    <div className="mx-3 mt-2 flex w-fit max-w-full items-center gap-2 rounded-md bg-zinc-100 px-2 py-1 text-xs text-zinc-700 dark:bg-zinc-800 dark:text-zinc-200">
                        <Paperclip className="size-3.5 shrink-0" />
                        <span className="truncate">{form.data.file.name}</span>
                        <button
                            type="button"
                            aria-label={t('Remove file')}
                            className="rounded hover:bg-zinc-200 dark:hover:bg-zinc-700"
                            onClick={() => {
                                form.setData('file', null);
                                if (picker.current) picker.current.value = '';
                            }}
                        >
                            <X className="size-3.5" />
                        </button>
                    </div>
                ) : null}
                {translated && translate ? (
                    <ReplyTranslationBox
                        translation={translation}
                        visitorLanguage={translate.language}
                        onKeyDown={onKeyDown}
                    />
                ) : null}
                <Textarea
                    ref={box}
                    aria-label={t('Message')}
                    placeholder={form.data.note ? t('Only agents see notes') : t('Type a message')}
                    rows={2}
                    maxLength={2000}
                    disabled={disabled}
                    className="max-h-40 min-h-14 resize-none border-0 bg-transparent px-3 shadow-none focus-visible:ring-0 dark:bg-transparent"
                    value={form.data.body}
                    onChange={(e) => {
                        form.setData('body', e.target.value);
                        if (!form.data.note) onTyping?.();
                    }}
                    onKeyDown={onKeyDown}
                    onPaste={onPaste}
                />
                <div className="flex items-center justify-between gap-2 px-2 pb-2">
                    <div className="flex items-center text-zinc-500 dark:text-zinc-400">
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
                            className="size-8"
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
                        {translate && !form.data.note ? (
                            <Button
                                type="button"
                                variant="ghost"
                                size="icon"
                                className="size-8"
                                aria-label={t('Translate')}
                                title={t('Translate')}
                                disabled={disabled || translation.busy || form.data.body.trim() === ''}
                                onClick={() => void translation.run()}
                            >
                                <Languages className={cn('size-4', translation.busy && 'animate-pulse')} />
                            </Button>
                        ) : null}
                    </div>
                    <Button size="sm" disabled={disabled || form.processing || unsendable}>
                        {form.data.note ? t('Add note') : t('Send')}
                        <SendHorizontal className="size-3.5" />
                    </Button>
                </div>
            </div>
            {failed ? (
                <p className="mt-1.5 flex items-center gap-2 text-xs text-red-600 dark:text-red-400">
                    {t('Not sent. Check your connection.')}
                    <button
                        type="button"
                        onClick={() => submit()}
                        disabled={form.processing}
                        className="inline-flex items-center gap-1 font-medium underline-offset-2 hover:underline"
                    >
                        <RotateCw className={cn('size-3', form.processing && 'animate-spin')} />
                        {t('Try again')}
                    </button>
                </p>
            ) : null}
            <FieldError message={form.errors.body ?? form.errors.file} />
        </form>
    );
}

function ModeTab({ active, onClick, children }: { active: boolean; onClick: () => void; children: ReactNode }) {
    return (
        <button
            type="button"
            onClick={onClick}
            className={cn(
                'rounded-md px-2 py-1 transition-colors',
                active
                    ? 'bg-zinc-100 text-zinc-900 dark:bg-zinc-800 dark:text-zinc-50'
                    : 'text-zinc-500 hover:text-zinc-900 dark:text-zinc-400 dark:hover:text-zinc-50',
            )}
        >
            {children}
        </button>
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
                <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="size-8"
                    aria-label={label}
                    disabled={disabled}
                >
                    {icon}
                </Button>
            </PopoverTrigger>
            <PopoverContent align="start" className="w-72 p-2">
                {children}
            </PopoverContent>
        </Popover>
    );
}
