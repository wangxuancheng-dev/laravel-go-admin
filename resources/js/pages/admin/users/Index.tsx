import { Link, usePage } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { Pagination } from '@/components/pagination';
import { RecordActions } from '@/components/record-actions';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Page } from '@/components/page';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';
import type { Paginator, SharedProps, User } from '@/types';

const columnHelper = createColumnHelper<User>();

export default function UsersIndex({ users }: { users: Paginator<User> }) {
    const base = useBase();
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const manage = useCan()('users.manage');
    const currentUserId = usePage<SharedProps>().props.auth.user?.id;
    const columns = useMemo(
        () => [
            columnHelper.accessor('id', { header: 'ID' }),
            columnHelper.accessor('name', { header: t('Name') }),
            columnHelper.accessor('email', { header: t('Email') }),
            columnHelper.display({
                id: 'roles',
                header: t('Roles'),
                cell: ({ row }) => (
                    <div className="flex flex-wrap gap-1">
                        {(row.original.roles ?? []).map((role) => (
                            <Badge key={role.id} variant="secondary">
                                {role.name}
                            </Badge>
                        ))}
                    </div>
                ),
            }),
            columnHelper.accessor('created_at', {
                header: t('Created'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            ...(manage
                ? [
                      columnHelper.display({
                          id: 'actions',
                          header: t('Actions'),
                          cell: ({ row }) => (
                              <RecordActions
                                  href={`${base}/users/${row.original.id}`}
                                  name={row.original.name}
                                  canDelete={row.original.id !== currentUserId}
                              />
                          ),
                      }),
                  ]
                : []),
        ],
        [base, t, formatDateTime, manage, currentUserId],
    );

    return (
        <Page
            title={t('Users')}
            actions={
                manage && (
                    <Button asChild>
                        <Link href={`${base}/users/create`}>{t('New user')}</Link>
                    </Button>
                )
            }
        >
            <div className="space-y-4">
                <DataTable columns={columns} data={users.data} />
                <Pagination paginator={users} />
            </div>
        </Page>
    );
}
