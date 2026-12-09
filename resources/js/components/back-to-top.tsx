import { ArrowUp } from 'lucide-react';
import { useEffect, useState } from 'react';

import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';
import { mainScroller, scrollMainTo } from '@/lib/scroll-main';
import { cn } from '@/lib/utils';

/** Floating control that scrolls the admin `<main>` back to the top. */
export function BackToTop({ threshold = 320, onClick }: { threshold?: number; onClick?: () => void }) {
    const t = useT();
    const [visible, setVisible] = useState(false);

    useEffect(() => {
        const main = mainScroller();
        if (!main) return;

        function onScroll() {
            setVisible((main?.scrollTop ?? 0) > threshold);
        }

        onScroll();
        main.addEventListener('scroll', onScroll, { passive: true });
        return () => main.removeEventListener('scroll', onScroll);
    }, [threshold]);

    return (
        <Button
            type="button"
            variant="outline"
            size="icon"
            aria-label={t('Back to top')}
            title={t('Back to top')}
            onClick={() => {
                onClick?.();
                scrollMainTo(0);
            }}
            className={cn(
                'fixed right-4 bottom-4 z-40 size-10 rounded-full border-zinc-200 bg-white shadow-md transition-[opacity,transform] dark:border-zinc-700 dark:bg-zinc-900 md:right-6 md:bottom-6',
                visible ? 'translate-y-0 opacity-100' : 'pointer-events-none translate-y-2 opacity-0',
            )}
        >
            <ArrowUp className="size-4" aria-hidden />
        </Button>
    );
}
