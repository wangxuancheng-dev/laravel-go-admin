import { Link } from '@inertiajs/react';
import { ChevronLeft, ChevronRight } from 'lucide-react';

import { PageTitle } from '@/components/page-title';
import { SiteShell } from '@/components/site-shell';
import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';

import { OrderList, SitePanel, type MemberOrder } from './OrderParts';

export default function MemberOrders({
    orders,
    older,
    paged,
}: {
    orders: MemberOrder[];
    older: number | null;
    paged: boolean;
}) {
    const t = useT();
    return (
        <SiteShell>
            <PageTitle title={t('My orders')} />
            <h1 className="mb-6 text-2xl font-semibold tracking-tight">{t('My orders')}</h1>
            <SitePanel>
                <OrderList orders={orders} />
            </SitePanel>
            {paged || older ? (
                <div className="mt-4 flex justify-between">
                    {paged ? (
                        <Button asChild variant="ghost" size="sm">
                            <Link href="/members/orders">
                                <ChevronLeft /> {t('Newest')}
                            </Link>
                        </Button>
                    ) : (
                        <span />
                    )}
                    {older ? (
                        <Button asChild variant="outline" size="sm">
                            <Link href={`/members/orders?before=${older}`}>
                                {t('Older orders')} <ChevronRight />
                            </Link>
                        </Button>
                    ) : null}
                </div>
            ) : null}
        </SiteShell>
    );
}
