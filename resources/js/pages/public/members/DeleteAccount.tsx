import { useForm } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { PasswordField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from '@/components/ui/dialog';
import { useT } from '@/lib/i18n';

/** Deletes the member's own account, for good, once they confirm. */
export function DeleteAccount({ hasPassword, className }: { hasPassword: boolean; className?: string }) {
    const t = useT();
    const [open, setOpen] = useState(false);
    const form = useForm({ current_password: '' });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.delete('/members/account', { preserveScroll: true });
    }

    return (
        <>
            <Button type="button" variant="ghost" className={className} onClick={() => setOpen(true)}>
                {t('Delete account')}
            </Button>
            <Dialog open={open} onOpenChange={setOpen}>
                <DialogContent>
                    <DialogTitle>{t('Delete account')}</DialogTitle>
                    <DialogDescription>
                        {t(
                            'Your profile, sign-ins and support chats are erased for good. Past orders are kept as records, no longer linked to you.',
                        )}
                    </DialogDescription>
                    <form className="grid gap-4" onSubmit={submit}>
                        {hasPassword ? (
                            <PasswordField
                                id="delete_current_password"
                                label={t('Current password')}
                                autoComplete="current-password"
                                required
                                value={form.data.current_password}
                                onChange={(e) => form.setData('current_password', e.target.value)}
                                error={form.errors.current_password}
                            />
                        ) : null}
                        <DialogFooter>
                            <Button type="button" variant="outline" onClick={() => setOpen(false)}>
                                {t('Cancel')}
                            </Button>
                            <Button type="submit" variant="destructive" disabled={form.processing}>
                                {t('Delete account')}
                            </Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>
        </>
    );
}
