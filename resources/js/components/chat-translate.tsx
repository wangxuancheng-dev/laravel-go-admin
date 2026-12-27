import { X } from 'lucide-react';
import { useState, type KeyboardEvent } from 'react';

import { Button } from '@/components/ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Textarea } from '@/components/ui/textarea';
import { findLanguage, languageOptions } from '@/lib/chat-languages';
import { requestJSON } from '@/lib/http';
import { useT } from '@/lib/i18n';
import { toast } from '@/lib/toast';
import { cn } from '@/lib/utils';

const rememberKey = 'support.translate-to';

/** Asks url for a translation, saying why in a toast when there is none. */
function useTranslate(url: string) {
    const t = useT();
    const [busy, setBusy] = useState(false);
    async function translate(data: { language: string; body?: string }) {
        setBusy(true);
        try {
            const answer = await requestJSON<{ text: string }>(url, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(data),
            });
            return answer?.text ?? '';
        } catch (error) {
            toast.error(error instanceof Error ? error.message : t('Could not load.'));
            return '';
        } finally {
            setBusy(false);
        }
    }
    return { busy, translate };
}

/**
 * A message's translation on request, into the language the reader picked last or else their own. It lapses when
 * the message's words change.
 */
export function useMessageTranslation(url: string, body: string, ownLanguage: string) {
    const { busy, translate } = useTranslate(url);
    const [done, setDone] = useState<{ of: string; text: string; language: string } | null>(null);
    const current = done?.of === body ? done : null;

    async function run(picked?: string) {
        const remembered = findLanguage(languageOptions(ownLanguage), localStorage.getItem(rememberKey) ?? '');
        const language = picked ?? remembered?.value ?? ownLanguage;
        const text = await translate({ language });
        if (!text) return;
        if (picked) localStorage.setItem(rememberKey, picked);
        setDone({ of: body, text, language });
    }

    return { busy, run, text: current?.text ?? '', language: current?.language };
}

export type ReplyTranslation = { of: string; text: string; language: string };

/** A reply's translation as its writer checks it before sending; `stale` once the reply changed after it. */
export function useReplyTranslation(url: string, body: string, visitorLanguage: string) {
    const { busy, translate } = useTranslate(url);
    const [draft, setDraft] = useState<ReplyTranslation | null>(null);

    async function run(language = draft?.language ?? visitorLanguage) {
        const text = await translate({ body, language });
        if (text) setDraft({ of: body, text, language });
    }

    return { busy, run, draft, setDraft, stale: draft !== null && draft.of !== body };
}

export function ReplyTranslationBox({
    translation: { busy, run, draft, setDraft, stale },
    visitorLanguage,
    onKeyDown,
}: {
    translation: ReturnType<typeof useReplyTranslation>;
    visitorLanguage: string;
    onKeyDown: (event: KeyboardEvent<HTMLTextAreaElement>) => void;
}) {
    const t = useT();
    if (!draft) return null;
    return (
        <div className="mx-3 mt-2 rounded-md bg-sky-50 p-2 text-xs dark:bg-sky-950/40">
            <div className="flex items-center gap-2 text-zinc-600 dark:text-zinc-300">
                <span className="min-w-0 flex-1 truncate">
                    {stale ? t('The message changed. Translate it again.') : t('The visitor will read')}
                </span>
                {stale ? (
                    <Button
                        type="button"
                        size="sm"
                        variant="outline"
                        className="h-6 px-2 text-xs"
                        disabled={busy}
                        onClick={() => void run()}
                    >
                        {t('Translate')}
                    </Button>
                ) : null}
                <LanguagePicker
                    language={draft.language}
                    ownLanguage={visitorLanguage}
                    disabled={busy}
                    onPick={(language) => void run(language)}
                />
                <button
                    type="button"
                    aria-label={t('Send without translation')}
                    title={t('Send without translation')}
                    className="rounded p-0.5 text-zinc-500 hover:bg-zinc-200 dark:hover:bg-zinc-700"
                    onClick={() => setDraft(null)}
                >
                    <X className="size-3.5" />
                </button>
            </div>
            <Textarea
                aria-label={t('Translation')}
                rows={2}
                maxLength={5000}
                className={cn(
                    'mt-1 max-h-32 min-h-10 resize-none border-0 bg-transparent px-0 py-1 shadow-none focus-visible:ring-0 dark:bg-transparent',
                    stale && 'opacity-50',
                )}
                value={draft.text}
                onChange={(e) => setDraft({ ...draft, text: e.target.value })}
                onKeyDown={onKeyDown}
            />
        </div>
    );
}

/** A small list of languages; `ownLanguage` is offered under the tag it is stored as. */
export function LanguagePicker({
    language,
    ownLanguage,
    disabled,
    onPick,
}: {
    language: string;
    ownLanguage: string;
    disabled?: boolean;
    onPick: (language: string) => void;
}) {
    const t = useT();
    return (
        <Select value={language} disabled={disabled} onValueChange={onPick}>
            <SelectTrigger className="h-6 w-auto gap-1 px-1.5 text-xs shadow-none" aria-label={t('Language')}>
                <SelectValue />
            </SelectTrigger>
            <SelectContent>
                {languageOptions(ownLanguage).map((l) => (
                    <SelectItem key={l.value} value={l.value}>
                        {l.label}
                    </SelectItem>
                ))}
            </SelectContent>
        </Select>
    );
}
