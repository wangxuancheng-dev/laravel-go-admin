import { useForm } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { OfflineNotice } from '@/components/chat-thread';
import { EmptyState } from '@/components/empty-state';
import { TextareaField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { ChatWindow, VisitorChat, type VisitorConversation } from '@/components/visitor-chat';
import { chatPollInterval, usePollWhile } from '@/lib/poll';
import { useT } from '@/lib/i18n';

export default function HelpShow({
    available,
    open: online,
    conversation,
}: {
    available: boolean;
    open: boolean;
    conversation: VisitorConversation | null;
}) {
    const t = useT();
    const [fresh, setFresh] = useState(false);
    const open = conversation?.status === 'open';
    usePollWhile(open, ['conversation'], chatPollInterval);
    const frame = 'h-[calc(100dvh-14rem)] min-h-[28rem] max-w-3xl rounded-xl border shadow-xs';

    return (
        <Page title={t('Help')}>
            {!available ? (
                <EmptyState title={t('Support is not available right now.')} />
            ) : conversation && !fresh ? (
                <VisitorChat
                    conversation={conversation}
                    path="/admin/help"
                    title={t('Platform support')}
                    online={online}
                    className={frame}
                    onNew={() => setFresh(true)}
                />
            ) : (
                <ChatWindow title={t('Platform support')} online={online} className={frame}>
                    <div className="flex-1 space-y-4 overflow-y-auto p-5">
                        {online ? null : <OfflineNotice />}
                        <StartForm onStarted={() => setFresh(false)} />
                    </div>
                </ChatWindow>
            )}
        </Page>
    );
}

function StartForm({ onStarted }: { onStarted: () => void }) {
    const t = useT();
    const form = useForm({ body: '' });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post('/admin/help', { onSuccess: onStarted });
    }

    return (
        <form className="space-y-4" onSubmit={submit}>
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
