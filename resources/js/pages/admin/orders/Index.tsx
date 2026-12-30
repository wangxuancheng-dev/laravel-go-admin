import { router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { Combobox } from '@/components/combobox';
import { FilterField, ListFilters } from '@/components/list-filters';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useFormatAmount } from '@/lib/amount';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { listEmptyMessage, useListQuery } from '@/lib/list-query';
import { useBase, useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import type { CursorPaginator } from '@/types';

type Order = {
    id: number;
    number: string;
    user_id: number | null;
    amount: number;
    amount_scale: number;
    currency: string;
    status: string;
    product: string;
    paid_at: string | null;
    created_at: string;
};

type Snapshot = { sku?: string; name?: string };

const column = createColumnHelper<Order>();

function snapshot(order: Order): Snapshot {
    try {
        return JSON.parse(order.product) as Snapshot;
    } catch {
        return {};
    }
}

const statusVariant = {
    paid: 'success',
    pending: 'secondary',
    failed: 'default',
    cancelled: 'outline',
} as const;

export default function OrdersIndex({
    orders,
    total,
    q = '',
    status = '',
}: {
    orders: CursorPaginator<Order>;
    /** Deferred: undefined until the count returns. */
    total?: number;
    q?: string;
    status?: string;
}) {
    const t = useT();
    const base = useBase();
    const { confirmThen } = useVisitLock();
    const formatAmount = useFormatAmount();
    const formatDateTime = useFormatDateTime();
    const canManage = useCan()('orders.manage');
    const list = useListQuery(`${base}/orders`, { q, status });

    const columns = useMemo(
        () => [
            column.accessor('number', {
                header: t('Order number'),
                cell: (info) => <span className="font-mono text-xs">{info.getValue()}</span>,
            }),
            column.display({
                id: 'product',
                header: t('Product'),
                cell: ({ row }) => {
                    const item = snapshot(row.original);
                    return <span>{item.name ?? '-'}</span>;
                },
            }),
            column.display({
                id: 'amount',
                header: t('Amount'),
                cell: ({ row }) => formatAmount(row.original.amount, row.original.amount_scale, row.original.currency),
            }),
            column.accessor('status', {
                header: t('Status'),
                cell: (info) => (
                    <Badge variant={statusVariant[info.getValue() as keyof typeof statusVariant] ?? 'secondary'}>
                        {t(info.getValue())}
                    </Badge>
                ),
            }),
            column.accessor('created_at', {
                header: t('Created'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            column.accessor('paid_at', {
                header: t('Paid at'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            ...(canManage
                ? [
                      column.display({
                          id: 'actions',
                          header: t('Actions'),
                          cell: ({ row }) =>
                              row.original.status === 'pending' ? (
                                  <Button
                                      size="sm"
                                      variant="outline"
                                      onClick={() =>
                                          confirmThen(
                                              {
                                                  title: t('Cancel this order?'),
                                                  confirmLabel: t('Cancel order'),
                                                  destructive: true,
                                              },
                                              (opts) =>
                                                  router.post(`${base}/orders/${row.original.id}/cancel`, {}, opts),
                                          )
                                      }
                                  >
                                      {t('Cancel order')}
                                  </Button>
                              ) : null,
                      }),
                  ]
                : []),
        ],
        [t, formatDateTime, canManage, base, confirm, confirmThen],
    );

    return (
        <Page title={t('Orders')}>
            <div className="space-y-2">
                <ListFilters
                    list={list}
                    search="q"
                    searchPlaceholder={t('Order number starts with…')}
                    fields={{
                        status: { label: t('Status'), display: (value) => t(value) },
                    }}
                >
                    <FilterField id="status" label={t('Status')}>
                        <Combobox
                            id="status"
                            className="h-8 min-h-8 w-full sm:w-40"
                            clearable
                            placeholder={t('All statuses')}
                            options={[
                                { value: 'pending', label: t('pending') },
                                { value: 'paid', label: t('paid') },
                                { value: 'failed', label: t('failed') },
                                { value: 'cancelled', label: t('cancelled') },
                            ]}
                            value={list.values.status}
                            onChange={(status) => list.set({ status })}
                        />
                    </FilterField>
                </ListFilters>
                <DataTable
                    columns={columns}
                    data={orders.data}
                    getRowId={(row) => String(row.id)}
                    onRefresh={list.refresh}
                    loading={list.pending}
                    empty={listEmptyMessage(t, list, { empty: t('No orders.') })}
                />
                <Pagination paginator={orders} total={total} />
            </div>
        </Page>
    );
}
