import type { VisitHelperOptions } from '@inertiajs/core';
import { useCallback, useRef, useState } from 'react';

/**
 * Locks mutating Inertia visits against double-clicks.
 *
 * - `run(dispatch)` for immediate clicks (locks before the visit starts)
 * - `confirmThen(ask, dispatch)` for confirm-then-visit flows
 * - Or pass `visit()` into router options yourself and gate with `idle()`
 *
 * `visit()` unlocks on finish, cancel, or when `onBefore` returns false
 * (Inertia returns early in that case without calling onCancel/onFinish).
 */
export function useVisitLock() {
    const [busy, setBusy] = useState(false);
    const busyRef = useRef(false);

    const lock = useCallback(() => {
        busyRef.current = true;
        setBusy(true);
    }, []);

    const unlock = useCallback(() => {
        busyRef.current = false;
        setBusy(false);
    }, []);

    const idle = useCallback(() => !busyRef.current, []);

    const visit = useCallback(
        (extra: VisitHelperOptions = {}): VisitHelperOptions => {
            const { onStart, onFinish, onCancel, onBefore, preserveScroll = true, ...rest } = extra;
            return {
                ...rest,
                preserveScroll,
                onBefore: (pending) => {
                    const result = onBefore?.(pending);
                    // Inertia aborts here without onCancel/onFinish when false.
                    if (result === false) {
                        unlock();
                    }
                    return result;
                },
                onStart: (next) => {
                    lock();
                    onStart?.(next);
                },
                onFinish: (next) => {
                    unlock();
                    onFinish?.(next);
                },
                onCancel: () => {
                    unlock();
                    onCancel?.();
                },
            };
        },
        [lock, unlock],
    );

    /** Lock immediately, then dispatch with `visit()` options. */
    const run = useCallback(
        (dispatch: (opts: VisitHelperOptions) => void, extra?: VisitHelperOptions) => {
            if (busyRef.current) return;
            lock();
            try {
                dispatch(visit(extra));
            } catch (error) {
                unlock();
                throw error;
            }
        },
        [lock, unlock, visit],
    );

    /**
     * Lock during the confirm dialog; dispatch with `visit()` options on OK.
     * Unlock if the user cancels or ask/dispatch throws before the visit starts.
     */
    const confirmThen = useCallback(
        async (
            ask: () => Promise<boolean>,
            dispatch: (opts: VisitHelperOptions) => void,
            extra?: VisitHelperOptions,
        ) => {
            if (busyRef.current) return;
            lock();
            try {
                if (!(await ask())) {
                    unlock();
                    return;
                }
                dispatch(visit(extra));
            } catch (error) {
                unlock();
                throw error;
            }
        },
        [lock, unlock, visit],
    );

    return { busy, visit, run, lock, unlock, idle, confirmThen };
}
