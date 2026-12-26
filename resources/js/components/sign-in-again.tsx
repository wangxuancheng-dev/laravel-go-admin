import { router, usePage } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';

import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from '@/components/ui/dialog';
import { useT } from '@/lib/i18n';
import { useVisitLock } from '@/lib/visit-lock';
import type { SharedProps } from '@/types';

/**
 * Tells someone whose sign-in has run out to sign in again, with time to
 * finish first ("Later"). Signing in leads back to this page. The server
 * decides when: this computer's clock may be wrong, and a page the Back button
 * restores holds an old expiry, so the clock only says when to ask it.
 */
export function SignInAgain() {
    const { sign_in: signIn, impersonating } = usePage<SharedProps>().props;
    const t = useT();
    const { busy, run } = useVisitLock();
    const [now, setNow] = useState(() => Date.now());
    const [later, setLater] = useState(false);
    const askedAt = useRef(0);

    useEffect(() => {
        const timer = setInterval(() => setNow(Date.now()), 10_000);
        return () => clearInterval(timer);
    }, []);

    // Once the grace is over the answer is the login page.
    const due = signIn !== undefined && now >= (signIn.aged ? signIn.ends : signIn.until);
    useEffect(() => {
        if (!due || now - askedAt.current < 60_000) return;
        askedAt.current = now;
        router.reload({ only: ['sign_in'] });
    }, [due, now]);

    if (!signIn?.aged) return null;

    const minutes = Math.max(1, Math.ceil((signIn.ends - now) / 60_000));
    // An impersonated sign-in came from the platform console; nobody here has a password for it.
    const again = !impersonating && (
        <Button
            size={later ? 'sm' : undefined}
            variant={later ? 'outline' : undefined}
            disabled={busy}
            onClick={() => run((opts) => router.post('/login/again', {}, opts))}
        >
            {t('Sign in again')}
        </Button>
    );

    if (later) {
        return (
            <div
                role="status"
                className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-amber-200 bg-amber-50 px-4 py-2 text-sm text-amber-950 dark:border-amber-900 dark:bg-amber-950 dark:text-amber-100"
            >
                <p>{t('Your sign-in ends in {minutes} min.', { minutes })}</p>
                {again}
            </div>
        );
    }

    return (
        <Dialog open onOpenChange={(open) => !open && setLater(true)}>
            <DialogContent>
                <DialogTitle>{t('Your sign-in is about to end')}</DialogTitle>
                <DialogDescription>
                    {impersonating
                        ? t('Finish within {minutes} min, then open a new link from the platform console.', { minutes })
                        : t(
                              'Finish and save what you are doing, then sign in again: {minutes} min left. You will come back to this page.',
                              { minutes },
                          )}
                </DialogDescription>
                <DialogFooter>
                    <Button variant="outline" onClick={() => setLater(true)}>
                        {t('Later')}
                    </Button>
                    {again}
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
}
