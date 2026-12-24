import { Head, useForm, usePage } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { ChatEnded, ChatReply, ChatThread, OfflineNotice, type ChatMessage } from '@/components/chat-thread';
import { SelectField, TextareaField, TextField } from '@/components/form-fields';
import { LocaleSwitcher } from '@/components/locale-switcher';
import { Button } from '@/components/ui/button';
import { chatPollInterval, usePollWhile } from '@/lib/poll';
import { useT } from '@/lib/i18n';
import type { SharedProps } from '@/types';

type Conversation = { id: number; status: string; rating: number | null; messages: ChatMessage[] };

type Member = { name: string; email: string };

// Each in its own language, so a visitor finds theirs whatever the page is shown in.
const languages = [
    { value: 'en', label: 'English' },
    { value: 'zh-CN', label: '简体中文' },
    { value: 'zh-TW', label: '繁體中文' },
    { value: 'ja', label: '日本語' },
    { value: 'ko', label: '한국어' },
    { value: 'es', label: 'Español' },
    { value: 'fr', label: 'Français' },
    { value: 'de', label: 'Deutsch' },
    { value: 'pt', label: 'Português' },
    { value: 'ru', label: 'Русский' },
    { value: 'ar', label: 'العربية' },
    { value: 'vi', label: 'Tiếng Việt' },
    { value: 'th', label: 'ไทย' },
    { value: 'id', label: 'Bahasa Indonesia' },
];

/** Where the visitor opened support from: the widget passes its page, a link leaves a referrer. */
function fromPage() {
    if (typeof window === 'undefined') return '';
    return new URLSearchParams(window.location.search).get('from') ?? document.referrer;
}

function browserLanguage() {
    const tag = typeof navigator === 'undefined' ? 'en' : navigator.language;
    const exact = languages.find((l) => l.value.toLowerCase() === tag.toLowerCase());
    const base = languages.find((l) => l.value.split('-')[0] === tag.split('-')[0]);
    return (exact ?? base)?.value ?? 'en';
}

export default function Support({ open, conversation }: { open: boolean; conversation: Conversation | null }) {
    const { props } = usePage<SharedProps & { member_auth?: { member: Member | null } }>();
    const t = useT();
    const [fresh, setFresh] = useState(false);
    const member = props.member_auth?.member ?? null;
    usePollWhile(conversation?.status === 'open', ['conversation'], chatPollInterval);

    return (
        <>
            <Head title={t('Support')} />
            <div className="min-h-screen bg-white text-zinc-900 dark:bg-zinc-950 dark:text-zinc-50">
                <div className="absolute top-3 right-3 z-10 sm:top-4 sm:right-5">
                    <LocaleSwitcher />
                </div>
                <main className="mx-auto flex max-w-xl flex-col gap-6 px-4 py-12">
                    <h1 className="text-xl font-semibold">
                        {props.name ? `${props.name} · ${t('Support')}` : t('Support')}
                    </h1>
                    {conversation && !fresh ? (
                        <Chat conversation={conversation} onNew={() => setFresh(true)} />
                    ) : (
                        <>
                            {open ? null : <OfflineNotice />}
                            <StartForm member={member} onStarted={() => setFresh(false)} />
                        </>
                    )}
                </main>
            </div>
        </>
    );
}

/** A signed-in member's name and email are theirs; the server takes them from the account. */
function StartForm({ member, onStarted }: { member: Member | null; onStarted: () => void }) {
    const t = useT();
    const form = useForm({
        name: member?.name ?? '',
        email: member?.email ?? '',
        language: browserLanguage(),
        body: '',
        page: fromPage(),
    });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post('/support', { onSuccess: onStarted });
    }

    return (
        <form className="space-y-4" onSubmit={submit}>
            {member ? null : (
                <>
                    <TextField
                        id="name"
                        label={t('Your name')}
                        autoComplete="name"
                        required
                        maxLength={60}
                        value={form.data.name}
                        onChange={(e) => form.setData('name', e.target.value)}
                        error={form.errors.name}
                    />
                    <TextField
                        id="email"
                        type="email"
                        label={t('Email')}
                        hint={t('Optional, so we can write back if you leave.')}
                        autoComplete="email"
                        maxLength={200}
                        value={form.data.email}
                        onChange={(e) => form.setData('email', e.target.value)}
                        error={form.errors.email}
                    />
                </>
            )}
            <SelectField
                id="language"
                label={t('Your language')}
                value={form.data.language}
                onChange={(value) => form.setData('language', value)}
                options={languages}
                error={form.errors.language}
            />
            <TextareaField
                id="body"
                label={t('How can we help?')}
                required
                rows={4}
                maxLength={2000}
                value={form.data.body}
                onChange={(e) => form.setData('body', e.target.value)}
                error={form.errors.body}
            />
            <Button disabled={form.processing}>{t('Start chat')}</Button>
        </form>
    );
}

function Chat({ conversation, onNew }: { conversation: Conversation; onNew: () => void }) {
    const open = conversation.status === 'open';

    return (
        <div className="flex flex-col gap-4">
            <ChatThread messages={conversation.messages} mine="visitor" fileUrl={(id) => `/support/files/${id}`} />
            {open ? (
                <ChatReply url="/support/messages" />
            ) : (
                <ChatEnded rateUrl="/support/rating" rating={conversation.rating} onNew={onNew} />
            )}
        </div>
    );
}
