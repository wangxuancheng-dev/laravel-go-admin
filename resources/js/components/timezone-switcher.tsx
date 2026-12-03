import { Clock } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';
import { setTimezone, timezoneLabel, useTimezone, type Timezone } from '@/lib/timezone';

export function TimezoneSwitcher({ className }: { className?: string }) {
    const t = useT();
    const timezone = useTimezone();
    const next: Timezone = timezone === 'UTC' ? 'Asia/Shanghai' : 'UTC';

    return (
        <Button
            type="button"
            variant="ghost"
            size="sm"
            className={className}
            onClick={() => setTimezone(next)}
            aria-label={t('Switch timezone to {zone}', { zone: timezoneLabel(next) })}
            title={t('Timezone') + ': ' + timezoneLabel(timezone)}
        >
            <Clock className="h-4 w-4" />
            {timezoneLabel(timezone)}
        </Button>
    );
}
