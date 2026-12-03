import { Languages } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { setLocale, useLocale } from '@/lib/i18n';

export function LocaleSwitcher({ className }: { className?: string }) {
    const locale = useLocale();
    const next = locale === 'zh' ? 'en' : 'zh';

    return (
        <Button
            type="button"
            variant="ghost"
            size="sm"
            className={className}
            onClick={() => setLocale(next)}
            aria-label={next === 'en' ? 'Switch to English' : '切换到中文'}
        >
            <Languages className="h-4 w-4" />
            {next === 'en' ? 'English' : '中文'}
        </Button>
    );
}
