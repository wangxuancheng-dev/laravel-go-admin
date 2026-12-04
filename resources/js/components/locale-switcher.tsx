import { Languages } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { setLocale, useLocale, useT } from '@/lib/i18n';

export function LocaleSwitcher({ className }: { className?: string }) {
    const t = useT();
    const locale = useLocale();
    const next = locale === 'zh' ? 'en' : 'zh';

    return (
        <Button
            type="button"
            variant="ghost"
            size="sm"
            className={className}
            onClick={() => setLocale(next)}
            aria-label={next === 'en' ? t('Switch to English') : t('Switch to Chinese')}
        >
            <Languages className="h-4 w-4" />
            {next === 'en' ? t('English') : t('Chinese')}
        </Button>
    );
}
