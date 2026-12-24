import { useForm } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { ChatEnded, ChatReply, ChatThread, OfflineNotice, type ChatMessage } from '@/components/chat-thread';
import { EmptyState } from '@/components/empty-state';
import { TextareaField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { chatPollInterval, usePollWhile } from '@/lib/poll';
import { useT } from '@/lib/i18n';

type Conversation = { id: number; status: string; rating: number | null; messages: ChatMessage[] };

export default function HelpShow({
    available,
    open: online,
    conversation,
}: {
    available: boolean;
    open: boolean;
    conversation: Conversation | null;
}) {
    const t = useT();
    const [fresh, setFresh] = useState(false);
    const open = conversation?.status === 'open';
    usePollWhile(open, ['conversation'], chatPollInterval);

    return (
        <Page title={t('Help')}>
            <Card className="max-w-3xl">
                <CardContent className="flex flex-col gap-4 pt-6">
                    {!available ? (
                        <EmptyState title={t('Support is not available right now.')} />
                    ) : conversation && !fresh ? (
                        <>
                            <div className="max-h-[32rem] overflow-y-auto">
                                <ChatThread
                                    messages={conversation.messages}
                                    mine="visitor"
                                    fileUrl={(id) => `/help/files/${id}`}
                                />
                            </div>
                            {open ? (
                                <ChatReply url="/help/messages" />
                            ) : (
                                <ChatEnded
                                    rateUrl="/help/rating"
                                    rating={conversation.rating}
                                    onNew={() => setFresh(true)}
                                />
                            )}
                        </>
                    ) : (
                        <>
                            {online ? null : <OfflineNotice />}
                            <StartForm onStarted={() => setFresh(false)} />
                        </>
                    )}
                </CardContent>
            </Card>
        </Page>
    );
}

function StartForm({ onStarted }: { onStarted: () => void }) {
    const t = useT();
    const form = useForm({ body: '' });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post('/help', { onSuccess: onStarted });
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
