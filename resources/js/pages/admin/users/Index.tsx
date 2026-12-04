import { Link, router, usePage } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useState, type FormEvent } from 'react';

import { DataTable } from '@/components/data-table';
import { Pagination } from '@/components/pagination';
import { RecordActions } from '@/components/record-actions';
import { TrashToggle } from '@/components/trash-toggle';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Page } from '@/components/page';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';
import type { Paginator, Role, SharedProps, User } from '@/types';

const columnHelper = createColumnHelper<User>();

export default function UsersIndex({
    users,
    trash = false,
    q = '',
    role_id: roleID = 0,
    roles = [],
}: {
    users: Paginator<User>;
    trash?: boolean;
    q?: string;
    role_id?: number;
    roles?: Role[];
}) {
    const base = useBase();
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const manage = useCan()('users.manage');
    const currentUserId = usePage<SharedProps>().props.auth.user?.id;
    const [search, setSearch] = useState(q);
    const [role, setRole] = useState(roleID ? String(roleID) : '');
    const filtered = Boolean(q || roleID);

    const filterParams = useMemo(
        () => ({
            q: search.trim() || undefined,
            role_id: role || undefined,
        }),
        [search, role],
    );

    const columns = useMemo(
        () => [
            columnHelper.accessor('id', { header: t('ID') }),
            columnHelper.accessor('name', { header: t('Name') }),
            columnHelper.accessor('email', { header: t('Email') }),
            columnHelper.display({
                id: 'roles',
                header: t('Roles'),
                cell: ({ row }) => (
                    <div className="flex flex-wrap gap-1">
                        {(row.original.roles ?? []).map((item) => (
                            <Badge key={item.id} variant="secondary">
                                {item.name}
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
                                  canEdit={!trash}
                                  canDelete={row.original.id !== currentUserId}
                                  trash={trash}
                              />
                          ),
                      }),
                  ]
                : []),
        ],
        [base, t, formatDateTime, manage, currentUserId, trash],
    );

    function applyFilter(event: FormEvent) {
        event.preventDefault();
        router.get(
            `${base}/users`,
            {
                ...filterParams,
                trash: trash || undefined,
            },
            { preserveState: true },
        );
    }

    function clearFilter() {
        setSearch('');
        setRole('');
        router.get(`${base}/users`, { trash: trash || undefined }, { preserveState: true });
    }

    return (
        <Page
            title={trash ? t('Users trash') : t('Users')}
            actions={
                <div className="flex gap-2">
                    {manage && <TrashToggle href={`${base}/users`} trash={trash} params={filterParams} />}
                    {manage && !trash && (
                        <Button asChild>
                            <Link href={`${base}/users/create`}>{t('New user')}</Link>
                        </Button>
                    )}
                </div>
            }
        >
            <div className="space-y-4">
                <form className="flex flex-wrap items-end gap-3" onSubmit={applyFilter}>
                    <div className="space-y-1">
                        <Label htmlFor="q">{t('Search')}</Label>
                        <Input
                            id="q"
                            type="search"
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                            placeholder={t('Name or email')}
                            className="w-56"
                        />
                    </div>
                    <div className="space-y-1">
                        <Label htmlFor="role_id">{t('Role')}</Label>
                        <select
                            id="role_id"
                            className="flex h-9 min-w-40 rounded-md border border-zinc-200 bg-white px-3 text-sm"
                            value={role}
                            onChange={(e) => setRole(e.target.value)}
                        >
                            <option value="">{t('All roles')}</option>
                            {roles.map((item) => (
                                <option key={item.id} value={item.id}>
                                    {item.name}
                                </option>
                            ))}
                        </select>
                    </div>
                    <Button type="submit" size="sm">
                        {t('Filter')}
                    </Button>
                    <Button type="button" size="sm" variant="outline" onClick={clearFilter}>
                        {t('Clear')}
                    </Button>
                </form>
                <DataTable
                    columns={columns}
                    data={users.data}
                    empty={
                        filtered ? t('No results match your filters.') : trash ? t('Trash is empty.') : t('No users.')
                    }
                />
                <Pagination paginator={users} />
            </div>
        </Page>
    );
}
