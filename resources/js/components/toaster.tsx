import { CircleAlert, CircleCheck, X } from 'lucide-react';

import { useT } from '@/lib/i18n';
import { dismissToast, useToasts } from '@/lib/toast';
import { cn } from '@/lib/utils';

export function Toaster() {
    const t = useT();
    const toasts = useToasts();

    return (
        <div
            aria-live="polite"
            className="pointer-events-none fixed inset-x-4 top-4 z-[60] flex flex-col-reverse items-center gap-2"
        >
            {toasts.map((item, index) => {
                const Icon = item.kind === 'error' ? CircleAlert : CircleCheck;
                return (
                    <div
                        key={item.id}
                        role={item.kind === 'error' ? 'alert' : 'status'}
                        style={{ zIndex: 60 + index }}
                        className={cn(
                            'pointer-events-auto flex w-full max-w-md items-start gap-3 rounded-xl border bg-white/95 px-4 py-3 text-sm shadow-lg backdrop-blur-sm dark:bg-zinc-900/95',
                            item.kind === 'error'
                                ? 'border-red-200 text-red-800 dark:border-red-900 dark:text-red-200'
                                : 'border-zinc-200 text-zinc-700 dark:border-zinc-800 dark:text-zinc-300',
                        )}
                    >
                        <Icon
                            aria-hidden
                            className={cn(
                                'mt-0.5 h-4 w-4 shrink-0',
                                item.kind === 'error' ? 'text-red-500' : 'text-emerald-500',
                            )}
                        />
                        <p className="min-w-0 flex-1 break-words">{t(item.message)}</p>
                        <button
                            type="button"
                            aria-label={t('Dismiss')}
                            className="shrink-0 text-zinc-400 hover:text-zinc-700 dark:text-zinc-500 dark:hover:text-zinc-300"
                            onClick={() => dismissToast(item.id)}
                        >
                            <X className="h-4 w-4" />
                        </button>
                    </div>
                );
            })}
        </div>
    );
}
