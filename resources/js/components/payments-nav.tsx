import { Link, usePage } from '@inertiajs/react';

import { useT } from '@/lib/i18n';
import { cn, useBase, useCan } from '@/lib/utils';

type Tab = { href: string; label: string; manage?: boolean };

/** In-page tabs shared by payment console pages. */
export function PaymentsNav({
    active,
}: {
    active: 'payments' | 'statements' | 'credentials' | 'products' | 'collect-methods' | 'banks';
}) {
    const t = useT();
    const base = useBase();
    const can = useCan();
    const consoleName = usePage().props.console;
    const isPlatform = consoleName === 'platform';

    const tabs: Tab[] = [
        ...(!isPlatform ? [{ href: `${base}/payments`, label: t('Payments') }] : []),
        ...(!isPlatform ? [{ href: `${base}/payments/statements`, label: t('Statements') }] : []),
        { href: `${base}/payments/credentials`, label: t('Credentials') },
        { href: `${base}/payments/products`, label: t('Products') },
        ...(!isPlatform
            ? [{ href: `${base}/payments/collect-methods`, label: t('Collect methods'), manage: true }]
            : []),
        ...(isPlatform ? [{ href: `${base}/payments/banks`, label: t('Bank codes') }] : []),
    ];

    return (
        <nav className="mb-6 flex flex-wrap gap-1 border-b border-zinc-200 pb-px dark:border-zinc-800">
            {tabs.map((tab) => {
                if (tab.manage && !can('payments.manage') && !can('payments.view')) return null;
                const key = tab.href.split('/').pop() as typeof active;
                const isActive = key === active;
                return (
                    <Link
                        key={tab.href}
                        href={tab.href}
                        prefetch
                        className={cn(
                            '-mb-px border-b-2 px-3 py-2 text-sm font-medium transition-colors',
                            isActive
                                ? 'border-zinc-900 text-zinc-900 dark:border-zinc-100 dark:text-zinc-100'
                                : 'border-transparent text-zinc-500 hover:text-zinc-800 dark:text-zinc-400 dark:hover:text-zinc-200',
                        )}
                        aria-current={isActive ? 'page' : undefined}
                    >
                        {tab.label}
                    </Link>
                );
            })}
        </nav>
    );
}
