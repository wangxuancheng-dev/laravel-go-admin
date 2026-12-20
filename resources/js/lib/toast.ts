import { useSyncExternalStore } from 'react';

export type ToastKind = 'success' | 'error' | 'update';
export type Toast = { id: number; kind: ToastKind; message: string };

/** How long a success toast stays; the others stay until dismissed. */
export const TOAST_MS = 4000;

let toasts: Toast[] = [];
let nextId = 1;
const listeners = new Set<() => void>();

function emit() {
    for (const listener of listeners) listener();
}

export function dismissToast(id: number) {
    toasts = toasts.filter((item) => item.id !== id);
    emit();
}

function push(kind: ToastKind, message: string) {
    // Pages outside the console have no Toaster; they show their messages inline.
    if (listeners.size === 0 || !message) return;
    const id = nextId++;
    toasts = [...toasts.filter((item) => item.message !== message), { id, kind, message }].slice(-4);
    emit();
    if (kind === 'success') setTimeout(() => dismissToast(id), TOAST_MS);
}

/** Shows a short message in the console's corner. Messages are translated when shown. */
export const toast = {
    success: (message: string) => push('success', message),
    error: (message: string) => push('error', message),
    /** Comes with buttons to reload the page now or later. */
    update: (message: string) => push('update', message),
};

export function useToasts(): Toast[] {
    return useSyncExternalStore(
        (listener) => {
            listeners.add(listener);
            return () => listeners.delete(listener);
        },
        () => toasts,
        () => toasts,
    );
}
