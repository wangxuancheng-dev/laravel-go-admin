import { Link, usePage } from '@inertiajs/react';
import { Check, ChevronLeft, Clock, MessageCircle } from 'lucide-react';

import { CopyableSnippet } from '@/components/copy-button';
import { PageTitle } from '@/components/page-title';
import { SiteShell } from '@/components/site-shell';
import { Button } from '@/components/ui/button';
import { useFormatAmount } from '@/lib/amount';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';
import type { SharedProps } from '@/types';

import { OrderStatus, productLabel, SitePanel, type MemberOrder } from './OrderParts';

function Detail({ label, children }: { label: string; children: React.ReactNode }) {
    return (
        <div className="flex items-baseline justify-between gap-4 py-3 text-sm">
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="min-w-0 truncate text-right font-medium">{children}</dd>
        </div>
    );
}

function Step({ done, title, time }: { done: boolean; title: string; time?: string }) {
    return (
        <li className="relative flex gap-3 pb-6 last:pb-0">
            <span
                className={cn(
                    'z-10 flex size-6 shrink-0 items-center justify-center rounded-full ring-4 ring-white dark:ring-zinc-900',
                    done ? 'bg-primary text-primary-foreground' : 'bg-zinc-100 text-zinc-400 dark:bg-white/10',
                )}
            >
                {done ? <Check className="size-3.5" /> : <Clock className="size-3.5" />}
            </span>
            <span className="text-sm">
                <span className={cn('block font-medium', !done && 'text-muted-foreground')}>{title}</span>
                {time ? <span className="block text-xs text-muted-foreground">{time}</span> : null}
            </span>
        </li>
    );
}

export default function MemberOrder({ order }: { order: MemberOrder }) {
    const t = useT();
    const formatAmount = useFormatAmount();
    const formatDateTime = useFormatDateTime();
    const { support_page } = usePage<SharedProps>().props;
    const closed = order.status === 'failed' || order.status === 'cancelled';

    return (
        <SiteShell>
            <PageTitle title={order.number} />
            <Link
                href="/members/orders"
                className="mb-6 inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground"
            >
                <ChevronLeft className="size-4" /> {t('My orders')}
            </Link>
            <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_18rem]">
                <SitePanel>
                    <div className="border-b border-zinc-100 p-6 dark:border-white/5">
                        <div className="flex flex-wrap items-center gap-3">
                            <h1 className="text-lg font-semibold tracking-tight">{productLabel(order.product)}</h1>
                            <OrderStatus status={order.status} />
                        </div>
                        <p className="mt-4 text-3xl font-semibold tracking-tight tabular-nums">
                            {formatAmount(order.amount, order.amount_scale, order.currency)}
                        </p>
                    </div>
                    <dl className="divide-y divide-zinc-100 px-6 dark:divide-white/5">
                        <Detail label={t('Order number')}>
                            <CopyableSnippet value={order.number} />
                        </Detail>
                        <Detail label={t('Ordered at')}>{formatDateTime(order.created_at)}</Detail>
                        <Detail label={t('Paid at')}>{order.paid_at ? formatDateTime(order.paid_at) : '-'}</Detail>
                        <Detail label={t('Payment method')}>{order.provider ? t(order.provider) : '-'}</Detail>
                    </dl>
                </SitePanel>
                <aside className="grid content-start gap-6">
                    <SitePanel title={t('Progress')}>
                        <ol className="relative p-5 before:absolute before:top-8 before:bottom-8 before:left-[31px] before:w-px before:bg-zinc-200 dark:before:bg-white/10">
                            <Step done title={t('Order placed')} time={formatDateTime(order.created_at)} />
                            {closed ? (
                                <Step done={false} title={t(order.status)} />
                            ) : (
                                <Step
                                    done={order.status === 'paid'}
                                    title={order.status === 'paid' ? t('Paid') : t('Awaiting payment')}
                                    time={order.paid_at ? formatDateTime(order.paid_at) : undefined}
                                />
                            )}
                        </ol>
                    </SitePanel>
                    {support_page ? (
                        <Button asChild variant="outline" className="w-full">
                            <a href="/support">
                                <MessageCircle /> {t('Questions about this order?')}
                            </a>
                        </Button>
                    ) : null}
                </aside>
            </div>
        </SiteShell>
    );
}
