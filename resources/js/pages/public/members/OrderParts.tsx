import { Link } from '@inertiajs/react';
import { ChevronRight, Package } from 'lucide-react';

import { useFormatAmount } from '@/lib/amount';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';

export type MemberOrder = {
    id: number;
    number: string;
    status: string;
    amount: number;
    amount_scale: number;
    currency: string;
    product: string;
    paid_at: string | null;
    created_at: string;
    provider?: string;
};

export function productLabel(raw: string): string {
    try {
        const parsed = JSON.parse(raw) as { name?: string };
        return parsed.name || '-';
    } catch {
        return raw;
    }
}

const statusTone: Record<string, string> = {
    paid: 'bg-emerald-50 text-emerald-700 ring-emerald-600/20 dark:bg-emerald-500/10 dark:text-emerald-400',
    pending: 'bg-amber-50 text-amber-700 ring-amber-600/20 dark:bg-amber-500/10 dark:text-amber-400',
    failed: 'bg-red-50 text-red-700 ring-red-600/20 dark:bg-red-500/10 dark:text-red-400',
    cancelled: 'bg-zinc-100 text-zinc-600 ring-zinc-500/20 dark:bg-white/5 dark:text-zinc-400',
};

export function OrderStatus({ status }: { status: string }) {
    const t = useT();
    return (
        <span
            className={cn(
                'inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 text-xs font-medium ring-1 ring-inset',
                statusTone[status] ?? statusTone.cancelled,
            )}
        >
            <span className="size-1.5 rounded-full bg-current" />
            {t(status)}
        </span>
    );
}

export function OrderList({ orders }: { orders: MemberOrder[] }) {
    const t = useT();
    const formatAmount = useFormatAmount();
    const formatDateTime = useFormatDateTime();
    if (orders.length === 0) {
        return (
            <div className="flex flex-col items-center gap-2 px-6 py-12 text-center">
                <span className="flex size-11 items-center justify-center rounded-full bg-zinc-100 text-zinc-400 dark:bg-white/5">
                    <Package className="size-5" />
                </span>
                <p className="text-sm text-muted-foreground">{t('No orders yet.')}</p>
            </div>
        );
    }
    return (
        <ul className="divide-y divide-zinc-100 dark:divide-white/5">
            {orders.map((order) => (
                <li key={order.number}>
                    <Link
                        href={`/members/orders/${encodeURIComponent(order.number)}`}
                        className="group flex items-center gap-4 px-5 py-4 transition-colors hover:bg-zinc-50 dark:hover:bg-white/[0.03]"
                    >
                        <span className="hidden size-10 shrink-0 items-center justify-center rounded-xl bg-zinc-100 text-zinc-500 sm:flex dark:bg-white/5 dark:text-zinc-400">
                            <Package className="size-5" />
                        </span>
                        <span className="min-w-0 flex-1">
                            <span className="block truncate text-sm font-medium">{productLabel(order.product)}</span>
                            <span className="mt-0.5 block truncate text-xs text-muted-foreground">
                                {order.number} · {formatDateTime(order.created_at)}
                            </span>
                        </span>
                        <span className="flex shrink-0 flex-col items-end gap-1">
                            <span className="text-sm font-semibold tabular-nums">
                                {formatAmount(order.amount, order.amount_scale, order.currency)}
                            </span>
                            <OrderStatus status={order.status} />
                        </span>
                        <ChevronRight className="size-4 shrink-0 text-zinc-300 transition-transform group-hover:translate-x-0.5 dark:text-zinc-600" />
                    </Link>
                </li>
            ))}
        </ul>
    );
}

/** A white rounded panel, the building block of the member pages. */
export function SitePanel({
    title,
    action,
    children,
    className,
}: {
    title?: string;
    action?: React.ReactNode;
    children: React.ReactNode;
    className?: string;
}) {
    return (
        <section
            className={cn(
                'overflow-hidden rounded-2xl border border-zinc-200/70 bg-white shadow-xs dark:border-white/10 dark:bg-zinc-900',
                className,
            )}
        >
            {title ? (
                <header className="flex items-center justify-between gap-3 border-b border-zinc-100 px-5 py-3.5 dark:border-white/5">
                    <h2 className="text-sm font-semibold">{title}</h2>
                    {action}
                </header>
            ) : null}
            {children}
        </section>
    );
}
