import { Link, usePage } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { ListFilters } from '@/components/list-filters';
import { RecordActions } from '@/components/record-actions';
import { TrashToggle } from '@/components/trash-toggle';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Page } from '@/components/page';
import { dataScopeLabels } from '@/lib/departments';
import { useT } from '@/lib/i18n';
import { listEmptyMessage, useListQuery } from '@/lib/list-query';
import { useBase, useCan } from '@/lib/utils';
import type { Role, SharedProps } from '@/types';

const columnHelper = createColumnHelper<Role>();

export default function RolesIndex({
    roles,
    trash = false,
    q = '',
    sort = 'id',
    dir = 'asc',
}: {
    roles: Role[];
    trash?: boolean;
    q?: string;
    sort?: string;
    dir?: string;
}) {
    const base = useBase();
    const t = useT();
    const manage = useCan()('roles.manage');
    // Departments, and so data scopes, exist in the tenant console only.
    const scoped = usePage<SharedProps>().props.console === 'tenant';
    const list = useListQuery(
        `${base}/roles`,
        { q, sort, dir },
        {
            defaultSort: { column: 'id', dir: 'asc' },
            sortable: ['id', 'name', 'slug', 'created_at'],
            fixed: { trash: trash ? '1' : undefined },
        },
    );

    const columns = useMemo(
        () => [
            columnHelper.accessor('id', { header: t('ID') }),
            columnHelper.accessor('name', {
                header: t('Name'),
                cell: ({ row }) =>
                    manage && !trash ? (
                        <Link
                            href={`${base}/roles/${row.original.id}/edit`}
                            className="font-medium underline-offset-4 hover:underline"
                        >
                            {row.original.name}
                        </Link>
                    ) : (
                        <span className="font-medium">{row.original.name}</span>
                    ),
            }),
            columnHelper.accessor('slug', { header: t('Slug') }),
            columnHelper.accessor('description', {
                header: t('Description'),
                cell: (info) => info.getValue() || '-',
            }),
            ...(scoped
                ? [
                      columnHelper.display({
                          id: 'data_scope',
                          header: t('Data scope'),
                          cell: ({ row }) =>
                              t(
                                  dataScopeLabels[
                                      row.original.slug === 'admin' ? 'all' : (row.original.data_scope ?? 'all')
                                  ],
                              ),
                      }),
                  ]
                : []),
            columnHelper.display({
                id: 'permissions',
                header: t('Permissions'),
                cell: ({ row }) =>
                    row.original.slug === 'admin' ? (
                        <Badge variant="success">{t('All permissions')}</Badge>
                    ) : (
                        <div className="flex max-w-xl flex-wrap gap-1">
                            {(row.original.permissions ?? []).map((permission) => (
                                <Badge key={permission.id} variant="outline" title={permission.slug}>
                                    {t(permission.name)}
                                </Badge>
                            ))}
                        </div>
                    ),
            }),
            ...(manage
                ? [
                      columnHelper.display({
                          id: 'actions',
                          header: t('Actions'),
                          cell: ({ row }) => (
                              <RecordActions
                                  href={`${base}/roles/${row.original.id}`}
                                  name={row.original.name}
                                  canEdit={!trash}
                                  canDelete={row.original.slug !== 'admin'}
                                  trash={trash}
                              />
                          ),
                      }),
                  ]
                : []),
        ],
        [base, t, manage, trash, scoped],
    );

    return (
        <Page
            title={trash ? t('Roles trash') : t('Roles')}
            actions={
                <div className="flex gap-2">
                    {manage && <TrashToggle href={`${base}/roles`} trash={trash} params={list.params} />}
                    {manage && !trash && (
                        <Button asChild>
                            <Link href={`${base}/roles/create`}>{t('New role')}</Link>
                        </Button>
                    )}
                </div>
            }
        >
            <div className="space-y-4">
                <ListFilters list={list} search="q" searchPlaceholder={t('Name or slug')} />
                <DataTable
                    columns={columns}
                    data={roles}
                    onRefresh={list.refresh}
                    loading={list.pending}
                    {...list.tableSort}
                    empty={listEmptyMessage(t, list, { trash, empty: t('No roles.') })}
                    emptyAction={
                        list.active.length === 0 && !trash && manage ? (
                            <Button asChild size="sm">
                                <Link href={`${base}/roles/create`}>{t('New role')}</Link>
                            </Button>
                        ) : undefined
                    }
                />
            </div>
        </Page>
    );
}
