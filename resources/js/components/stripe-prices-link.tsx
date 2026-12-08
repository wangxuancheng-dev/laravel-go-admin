import { ExternalLink } from 'lucide-react';

import { useT } from '@/lib/i18n';

/** Opens the Stripe Dashboard prices list so operators can create catalog prices. */
export function StripePricesLink({ href }: { href?: string | null }) {
    const t = useT();
    if (!href) {
        return null;
    }
    return (
        <a
            href={href}
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1 text-xs text-zinc-500 underline-offset-4 hover:underline dark:text-zinc-400"
        >
            {t('Add in Stripe')}
            <ExternalLink aria-hidden className="h-3 w-3" />
        </a>
    );
}
