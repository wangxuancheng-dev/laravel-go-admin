import { useForm } from '@inertiajs/react';
import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from 'react';

import { FieldError } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Textarea } from '@/components/ui/textarea';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';

export type ChatMessage = {
    id: number;
    sender: string;
    body: string;
    translation: string;
    created_at: string;
};

/** Messages oldest first; `mine` is the sender shown on the right. A translation, when there is one, is shown with the original a click away. */
export function ChatThread({ messages, mine }: { messages: ChatMessage[]; mine: string }) {
    const end = useRef<HTMLDivElement>(null);
    const last = messages.at(-1)?.id;

    useEffect(() => {
        end.current?.scrollIntoView({ block: 'end' });
    }, [last]);

    return (
        <div className="flex flex-col gap-3">
            {messages.map((message) => (
                <Bubble key={message.id} message={message} own={message.sender === mine} />
            ))}
            <div ref={end} />
        </div>
    );
}

function Bubble({ message, own }: { message: ChatMessage; own: boolean }) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const [original, setOriginal] = useState(false);
    const translated = !own && message.translation !== '';

    return (
        <div className={cn('flex max-w-[80%] flex-col gap-1', own ? 'items-end self-end' : 'items-start self-start')}>
            <div
                className={cn(
                    'rounded-lg px-3 py-2 text-sm break-words whitespace-pre-wrap',
                    own ? 'bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900' : 'bg-zinc-100 dark:bg-zinc-800',
                )}
            >
                {translated && !original ? message.translation : message.body}
            </div>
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

/** A message box that posts `body` to url; Enter sends, Shift+Enter starts a new line. */
export function ChatReply({ url, disabled }: { url: string; disabled?: boolean }) {
    const t = useT();
    const form = useForm({ body: '' });

    function submit(event?: FormEvent) {
        event?.preventDefault();
        if (form.data.body.trim() === '' || form.processing) return;
        form.post(url, { preserveScroll: true, onSuccess: () => form.reset() });
    }

    function onKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
        if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
            event.preventDefault();
            submit();
        }
    }

    return (
        <form className="space-y-2" onSubmit={submit}>
            <Textarea
                aria-label={t('Message')}
                rows={3}
                maxLength={2000}
                disabled={disabled}
                value={form.data.body}
                onChange={(e) => form.setData('body', e.target.value)}
                onKeyDown={onKeyDown}
            />
            <FieldError message={form.errors.body} />
            <div className="flex justify-end">
                <Button disabled={disabled || form.processing || form.data.body.trim() === ''}>{t('Send')}</Button>
            </div>
        </form>
    );
}
