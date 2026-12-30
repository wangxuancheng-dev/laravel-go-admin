import { router, useForm } from '@inertiajs/react';
import { Pencil, Trash2 } from 'lucide-react';
import { useState, type FormEvent } from 'react';

import { type QuickReply } from '@/components/chat-reply';
import { useConfirm } from '@/components/confirm-dialog';
import { TextareaField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { fillForm, useDiscardConfirm } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';

const blank = { title: '', body: '' };

/** Add, change and delete the canned answers the console's agents share. */
export function QuickRepliesDialog({
    replies,
    open,
    onOpenChange,
}: {
    replies: QuickReply[];
    open: boolean;
    onOpenChange: (open: boolean) => void;
}) {
    const t = useT();
    const base = useBase();
    const confirm = useConfirm();
    const [editing, setEditing] = useState<number | null>(null);
    const form = useForm(blank);
    const discard = useDiscardConfirm(form.isDirty);

    function startOver() {
        fillForm(form, blank);
        form.clearErrors();
        setEditing(null);
    }

    function close() {
        startOver();
        onOpenChange(false);
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        const done = {
            preserveScroll: true,
            onSuccess: startOver,
        };
        if (editing === null) form.post(`${base}/support/replies`, done);
        else form.put(`${base}/support/replies/${editing}`, done);
    }

    function edit(reply: QuickReply) {
        setEditing(reply.id);
        fillForm(form, { title: reply.title, body: reply.body });
        form.clearErrors();
    }

    async function destroy(reply: QuickReply) {
        const ok = await confirm({
            title: t('Delete quick reply "{name}"?', { name: reply.title }),
            confirmLabel: t('Delete'),
            destructive: true,
        });
        if (ok) router.delete(`${base}/support/replies/${reply.id}`, { preserveScroll: true });
    }

    return (
        <Dialog open={open} onOpenChange={(next) => (next ? onOpenChange(true) : discard(close))}>
            <DialogContent className="sm:max-w-xl" aria-describedby={undefined}>
                <DialogTitle>{t('Quick replies')}</DialogTitle>
                <form onSubmit={submit} className="space-y-3">
                    <TextField
                        id="quick_reply_title"
                        label={t('Title')}
                        hint={t('Type / and the title in a reply to insert it.')}
                        maxLength={60}
                        value={form.data.title}
                        onChange={(e) => form.setData('title', e.target.value)}
                        error={form.errors.title}
                    />
                    <TextareaField
                        id="quick_reply_body"
                        label={t('Reply')}
                        rows={3}
                        maxLength={2000}
                        value={form.data.body}
                        onChange={(e) => form.setData('body', e.target.value)}
                        error={form.errors.body}
                    />
                    <div className="flex justify-end gap-2">
                        {editing !== null ? (
                            <Button type="button" variant="outline" onClick={startOver}>
                                {t('Cancel')}
                            </Button>
                        ) : null}
                        <Button disabled={form.processing}>{editing === null ? t('Add') : t('Save')}</Button>
                    </div>
                </form>
                {replies.length > 0 ? (
                    <ul className="max-h-72 divide-y divide-zinc-200 overflow-y-auto dark:divide-zinc-800">
                        {replies.map((reply) => (
                            <li key={reply.id} className="flex items-start gap-2 py-2 text-sm">
                                <div className="min-w-0 flex-1">
                                    <div className="font-medium">{reply.title}</div>
                                    <div className="truncate text-zinc-500 dark:text-zinc-400">{reply.body}</div>
                                </div>
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="icon"
                                    aria-label={t('Edit')}
                                    onClick={() => edit(reply)}
                                >
                                    <Pencil className="size-4" />
                                </Button>
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="icon"
                                    aria-label={t('Delete')}
                                    onClick={() => destroy(reply)}
                                >
                                    <Trash2 className="size-4" />
                                </Button>
                            </li>
                        ))}
                    </ul>
                ) : null}
            </DialogContent>
        </Dialog>
    );
}
