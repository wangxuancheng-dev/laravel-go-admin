import { Link } from '@inertiajs/react';

import { useT } from '@/lib/i18n';

/** Points operators at platform payment products for WeChat / Alipay plan renewals. */
export function PaymentProductsLink() {
    const t = useT();
    return (
        <Link
            href="/platform/payments/products"
            className="text-xs text-zinc-500 underline-offset-4 hover:underline dark:text-zinc-400"
        >
            {t('Set up products')}
        </Link>
    );
}
