import { router } from '@inertiajs/react';
import { useEffect, useRef } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { useT } from '@/lib/i18n';

/** Brings the first invalid field into view and focuses it, so long forms show what failed. */
export function focusFirstError() {
    // Wait for React to render the new errors before looking for them.
    requestAnimationFrame(() =>
        requestAnimationFrame(() => {
            const field = document.querySelector<HTMLElement>('[aria-invalid="true"]');
            if (!field) return;
            field.scrollIntoView({ behavior: 'smooth', block: 'center' });
            field.focus({ preventScroll: true });
        }),
    );
}

// The dirty forms on the page, oldest first: when several have edits, only the
// first one asks, so leaving opens one dialog.
const dirtyForms: object[] = [];

/**
 * Asks before leaving a page whose form has unsaved edits: in-app links get the
 * console's dialog, closing or reloading the tab gets the browser's own prompt.
 */
export function useUnsavedChanges(dirty: boolean) {
    const t = useT();
    const confirm = useConfirm();
    const leaving = useRef(false);

    useEffect(() => {
        if (!dirty) return;
        const form = {};
        dirtyForms.push(form);

        const onBeforeUnload = (event: BeforeUnloadEvent) => event.preventDefault();
        window.addEventListener('beforeunload', onBeforeUnload);

        const stop = router.on('before', (event) => {
            const visit = event.detail.visit;
            // Saving the form, polling and partial reloads stay on the page.
            if (dirtyForms[0] !== form) return;
            if (leaving.current || visit.method !== 'get' || visit.only.length > 0 || visit.async) return;

            void confirm({
                title: t('Leave without saving?'),
                description: t('Your changes on this page will be lost.'),
                confirmLabel: t('Leave page'),
                destructive: true,
            }).then((ok) => {
                if (!ok) return;
                leaving.current = true;
                router.visit(visit.url, { preserveState: visit.preserveState, preserveScroll: visit.preserveScroll });
            });
            return false;
        });

        return () => {
            dirtyForms.splice(dirtyForms.indexOf(form), 1);
            window.removeEventListener('beforeunload', onBeforeUnload);
            stop();
        };
    }, [dirty, confirm, t]);
}
