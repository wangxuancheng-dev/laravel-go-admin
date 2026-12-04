import { Link } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { RecordActions } from '@/components/record-actions';
import { TrashToggle } from '@/components/trash-toggle';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Page } from '@/components/page';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';
import type { Role } from '@/types';

const columnHelper = createColumnHelper<Role>();

export default function RolesIndex({ roles, trash = false }: { roles: Role[]; trash?: boolean }) {
    const base = useBase();
    const t = useT();
    const manage = useCan()('roles.manage');
    const columns = useMemo(
        () => [
            columnHelper.accessor('id', { header: 'ID' }),
            columnHelper.accessor('name', { header: t('Name') }),
            columnHelper.accessor('slug', { header: t('Slug') }),
            columnHelper.accessor('description', {
                header: t('Description'),
                cell: (info) => info.getValue() || '-',
            }),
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
        [base, t, manage, trash],
    );

    return (
        <Page
            title={trash ? t('Roles trash') : t('Roles')}
            actions={
                <div className="flex gap-2">
                    {manage && <TrashToggle href={`${base}/roles`} trash={trash} />}
                    {manage && !trash && (
                        <Button asChild>
                            <Link href={`${base}/roles/create`}>{t('New role')}</Link>
                        </Button>
                    )}
                </div>
            }
        >
            <DataTable columns={columns} data={roles} />
        </Page>
    );
}
