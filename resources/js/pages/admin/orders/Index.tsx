import { router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { DataTable } from '@/components/data-table';
import { FilterField, filterSelectClass, ListFilters } from '@/components/list-filters';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { listEmptyMessage, useListQuery } from '@/lib/list-query';
import { useBase, useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import type { Paginator } from '@/types';

type Order = {
    id: number;
    number: string;
    user_id: number | null;
    amount: number;
    currency: string;
    status: string;
    product: string;
    paid_at: string | null;
    created_at: string;
};

type Snapshot = { sku?: string; name?: string; quantity?: number };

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
    q = '',
    status = '',
}: {
    orders: Paginator<Order>;
    q?: string;
    status?: string;
}) {
    const t = useT();
    const base = useBase();
    const confirm = useConfirm();
    const { confirmThen } = useVisitLock();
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
                    return (
                        <span>
                            {item.name ?? '-'}
                            {item.quantity && item.quantity > 1 ? ` × ${item.quantity}` : ''}
                        </span>
                    );
                },
            }),
            column.display({
                id: 'amount',
                header: t('Amount'),
                cell: ({ row }) => `${row.original.amount.toLocaleString()} ${row.original.currency.toUpperCase()}`,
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
                header: t('Paid'),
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
                                              () =>
                                                  confirm({
                                                      title: t('Cancel this order?'),
                                                      confirmLabel: t('Cancel order'),
                                                      destructive: true,
                                                  }),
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
            <div className="space-y-4">
                <ListFilters
                    list={list}
                    search="q"
                    searchPlaceholder={t('Order number starts with…')}
                    fields={{
                        status: { label: t('Status'), display: (value) => t(value) },
                    }}
                >
                    <FilterField id="status" label={t('Status')}>
                        <select
                            id="status"
                            className={filterSelectClass}
                            value={list.values.status}
                            onChange={(e) => list.set({ status: e.target.value })}
                        >
                            <option value="">{t('All statuses')}</option>
                            <option value="pending">{t('pending')}</option>
                            <option value="paid">{t('paid')}</option>
                            <option value="failed">{t('failed')}</option>
                            <option value="cancelled">{t('cancelled')}</option>
                        </select>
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
                <Pagination paginator={orders} />
            </div>
        </Page>
    );
}
