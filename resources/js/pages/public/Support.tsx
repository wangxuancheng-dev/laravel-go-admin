import { Head, useForm, usePage } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { OfflineNotice } from '@/components/chat-thread';
import { ConfirmProvider } from '@/components/confirm-dialog';
import { SelectField, TextareaField, TextField } from '@/components/form-fields';
import { LocaleSwitcher } from '@/components/locale-switcher';
import { ChatWindow, VisitorChat, type VisitorConversation } from '@/components/visitor-chat';
import { Button } from '@/components/ui/button';
import { chatPollInterval, usePollWhile } from '@/lib/poll';
import { useT } from '@/lib/i18n';
import type { SharedProps } from '@/types';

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

/** The order a member asks about (`/support?order=…`), named in their message for them to finish; sending drops it from the URL. */
function orderIn(url: string) {
    const order = new URLSearchParams(url.split('?')[1]).get('order') ?? '';
    return /^[\w-]{1,64}$/.test(order) ? order : '';
}

function browserLanguage() {
    const tag = typeof navigator === 'undefined' ? 'en' : navigator.language;
    const exact = languages.find((l) => l.value.toLowerCase() === tag.toLowerCase());
    const base = languages.find((l) => l.value.split('-')[0] === tag.split('-')[0]);
    return (exact ?? base)?.value ?? 'en';
}

export default function Support({
    open,
    conversation,
    unavailable,
}: {
    open: boolean;
    conversation: VisitorConversation | null;
    /** Visitors go to outside links, and every one of them is offline. */
    unavailable?: boolean;
}) {
    const { props, url } = usePage<SharedProps & { member_auth?: { member: Member | null } }>();
    const t = useT();
    const order = orderIn(url);
    const draft = order ? `${t('Order number')}: ${order}\n` : '';
    // A question about an order starts a new chat when the last one ended.
    const [fresh, setFresh] = useState(order !== '' && conversation?.status !== 'open');
    const member = props.member_auth?.member ?? null;
    usePollWhile(conversation?.status === 'open', ['conversation'], chatPollInterval);
    const title = props.name ? `${props.name} · ${t('Support')}` : t('Support');
    // Full screen in the widget's small window and on phones; a floating card on larger screens.
    const frame = 'h-dvh w-full sm:h-[min(44rem,calc(100dvh-3rem))] sm:max-w-lg sm:rounded-2xl sm:border sm:shadow-xl';

    return (
        <ConfirmProvider>
            <Head title={t('Support')} />
            <div className="flex min-h-dvh items-center justify-center bg-zinc-100 text-zinc-900 sm:p-6 dark:bg-zinc-900 dark:text-zinc-50">
                <div className="absolute top-3 right-3 z-10 sm:top-4 sm:right-5">
                    <LocaleSwitcher />
                </div>
                {conversation && !fresh ? (
                    <VisitorChat
                        conversation={conversation}
                        path="/support"
                        title={title}
                        online={open}
                        className={frame}
                        onNew={() => setFresh(true)}
                        draft={draft}
                    />
                ) : (
                    <ChatWindow title={title} online={open} className={frame}>
                        <div className="flex-1 space-y-5 overflow-y-auto p-5">
                            {unavailable ? (
                                <p className="rounded-md border border-amber-300 bg-amber-50 px-3 py-2 text-sm text-amber-950 dark:border-amber-800 dark:bg-amber-950 dark:text-amber-100">
                                    {t('Support is not available right now.')}
                                </p>
                            ) : (
                                <>
                                    <div className="space-y-1">
                                        <h1 className="text-lg font-semibold">{t('How can we help?')}</h1>
                                        <p className="text-sm text-zinc-500 dark:text-zinc-400">
                                            {t('Tell us a little about yourself and we will reply here.')}
                                        </p>
                                    </div>
                                    {open ? null : <OfflineNotice />}
                                    <StartForm member={member} draft={draft} onStarted={() => setFresh(false)} />
                                </>
                            )}
                        </div>
                    </ChatWindow>
                )}
            </div>
        </ConfirmProvider>
    );
}

/** A signed-in member's name and email are theirs; the server takes them from the account. */
function StartForm({ member, draft, onStarted }: { member: Member | null; draft: string; onStarted: () => void }) {
    const t = useT();
    const form = useForm({
        name: member?.name ?? '',
        email: member?.email ?? '',
        language: browserLanguage(),
        body: draft,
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
                label={t('Message')}
                required
                rows={4}
                maxLength={2000}
                value={form.data.body}
                onChange={(e) => form.setData('body', e.target.value)}
                error={form.errors.body}
            />
            <Button className="w-full" disabled={form.processing}>
                {t('Start chat')}
            </Button>
        </form>
    );
}
