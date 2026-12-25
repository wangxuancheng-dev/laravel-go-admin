import { router } from '@inertiajs/react';

import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useT } from '@/lib/i18n';
import { toast } from '@/lib/toast';
import type { TenantDomain } from '@/types';

/** What a verified domain serves; url is the domain's own path in this console. */
export function DomainPurposeSelect({
    domain,
    url,
    disabled,
}: {
    domain: TenantDomain;
    url: string;
    disabled?: boolean;
}) {
    const t = useT();
    return (
        <Select
            // Radix forbids an empty item value.
            value={domain.purpose || 'both'}
            disabled={disabled}
            onValueChange={(value) =>
                router.put(
                    url,
                    { purpose: value === 'both' ? '' : value },
                    { preserveScroll: true, onError: (errors) => toast.error(errors.purpose) },
                )
            }
        >
            <SelectTrigger className="h-8 w-44" aria-label={t('What {host} serves', { host: domain.host })}>
                <SelectValue />
            </SelectTrigger>
            <SelectContent>
                <SelectItem value="both">{t('Console and visitors')}</SelectItem>
                <SelectItem value="console">{t('Console only')}</SelectItem>
                <SelectItem value="public">{t('Visitors only')}</SelectItem>
            </SelectContent>
        </Select>
    );
}
