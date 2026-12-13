import { Link, router, usePage } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useCallback, useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { Pagination } from '@/components/pagination';
import { Combobox } from '@/components/combobox';
import { useConfirm } from '@/components/confirm-dialog';
import { FilterField, ListFilters } from '@/components/list-filters';
import { RecordActions } from '@/components/record-actions';
import { TrashToggle } from '@/components/trash-toggle';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { DropdownMenuItem } from '@/components/ui/dropdown-menu';
import { Page } from '@/components/page';
import { departmentOptions } from '@/lib/departments';
import { formatRelative, useFormatDateTime, useLocale, useT } from '@/lib/i18n';
import { listEmptyMessage, useListQuery } from '@/lib/list-query';
import { useBase, useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import type { Department, Paginator, Role, SharedProps, User } from '@/types';

const columnHelper = createColumnHelper<User>();

const statusLabels: Record<string, string> = {
    enabled: 'Enabled',
    disabled: 'Disabled',
};

export default function UsersIndex({
    users,
    trash = false,
    q = '',
    role_id: roleID = 0,
    department_id: departmentID = 0,
    departments = [],
    online = false,
    status = '',
    online_since: onlineSince,
    roles = [],
    user_limit: userLimit = null,
}: {
    users: Paginator<User>;
    trash?: boolean;
    q?: string;
    role_id?: number;
    department_id?: number;
    /** Departments the viewer may filter by; empty in the platform console. */
    departments?: Department[];
    online?: boolean;
    status?: string;
    online_since: string;
    roles?: Role[];
    /** The plan's user limit and how much of it is used; null without one. */
    user_limit?: { used: number; limit: number } | null;
}) {
    const base = useBase();
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const locale = useLocale();
    const manage = useCan()('users.manage');
    const currentUserId = usePage<SharedProps>().props.auth.user?.id;
    const confirm = useConfirm();
    const { busy, confirmThen } = useVisitLock();
    const list = useListQuery(
        `${base}/users`,
        {
            q,
            role_id: roleID ? String(roleID) : '',
            department_id: departmentID ? String(departmentID) : '',
            online: online ? '1' : '',
            status,
        },
        {
            fixed: { trash: trash ? '1' : undefined },
        },
    );
    const signOut = useCallback(
        (user: User) =>
            confirmThen(
                () =>
                    confirm({
                        title: t('Sign out all sessions for {name}?', { name: user.name }),
                        description: t('Every browser and device signed in as this user is signed out.'),
                        confirmLabel: t('Sign out all sessions'),
                        destructive: true,
                    }),
                (opts) => router.post(`${base}/users/${user.id}/sessions/revoke`, {}, opts),
            ),
        [base, t, confirm, confirmThen],
    );
    const disableUser = useCallback(
        (user: User) =>
            confirmThen(
                () =>
                    confirm({
                        title: t('Disable {name}?', { name: user.name }),
                        description: t('They are signed out everywhere and cannot sign in again until enabled.'),
                        confirmLabel: t('Disable user'),
                        destructive: true,
                    }),
                (opts) => router.post(`${base}/users/${user.id}/disable`, {}, opts),
            ),
        [base, t, confirm, confirmThen],
    );
    const enableUser = useCallback(
        (user: User) =>
            confirmThen(
                () =>
                    confirm({
                        title: t('Enable {name}?', { name: user.name }),
                        description: t('They can sign in again with their existing password.'),
                        confirmLabel: t('Enable user'),
                    }),
                (opts) => router.delete(`${base}/users/${user.id}/disable`, opts),
            ),
        [base, t, confirm, confirmThen],
    );
    const roleName = (id: string) => roles.find((item) => String(item.id) === id)?.name ?? id;
    const departmentName = (id: string) => departments.find((item) => String(item.id) === id)?.name ?? id;
    const hasDepartments = departments.length > 0;

    const columns = useMemo(
        () => [
            columnHelper.accessor('id', { header: t('ID') }),
            columnHelper.accessor('name', {
                header: t('Name'),
                cell: ({ row }) => (
                    <div className="flex flex-wrap items-center gap-2">
                        {manage && !trash ? (
                            <Link
                                href={`${base}/users/${row.original.id}/edit`}
                                className="font-medium underline-offset-4 hover:underline"
                            >
                                {row.original.name}
                            </Link>
                        ) : (
                            <span className="font-medium">{row.original.name}</span>
                        )}
                        {row.original.disabled_at ? (
                            <Badge className="border-transparent bg-red-100 text-red-800 dark:bg-red-950 dark:text-red-300">
                                {t('Disabled')}
                            </Badge>
                        ) : null}
                    </div>
                ),
            }),
            columnHelper.accessor('email', { header: t('Email') }),
            ...(hasDepartments
                ? [
                      columnHelper.display({
                          id: 'department',
                          header: t('Department'),
                          cell: ({ row }) => row.original.department?.name ?? '-',
                      }),
                  ]
                : []),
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
            columnHelper.accessor('last_active_at', {
                header: t('Last active'),
                cell: (info) => {
                    const value = info.getValue();
                    if (!value) return '-';
                    if (Date.parse(value) >= Date.parse(onlineSince)) {
                        return (
                            <span className="inline-flex items-center gap-1.5 text-emerald-700 dark:text-emerald-400">
                                <span aria-hidden className="h-2 w-2 rounded-full bg-emerald-500" />
                                {t('Online')}
                            </span>
                        );
                    }
                    return <span title={formatDateTime(value)}>{formatRelative(locale, value, Date.now())}</span>;
                },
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
                              >
                                  {!trash && row.original.id !== currentUserId ? (
                                      <>
                                          <DropdownMenuItem
                                              disabled={busy}
                                              onSelect={(event) => {
                                                  event.preventDefault();
                                                  void signOut(row.original);
                                              }}
                                          >
                                              {t('Sign out all sessions')}
                                          </DropdownMenuItem>
                                          {row.original.disabled_at ? (
                                              <DropdownMenuItem
                                                  disabled={busy}
                                                  onSelect={(event) => {
                                                      event.preventDefault();
                                                      void enableUser(row.original);
                                                  }}
                                              >
                                                  {t('Enable user')}
                                              </DropdownMenuItem>
                                          ) : (
                                              <DropdownMenuItem
                                                  disabled={busy}
                                                  onSelect={(event) => {
                                                      event.preventDefault();
                                                      void disableUser(row.original);
                                                  }}
                                              >
                                                  {t('Disable user')}
                                              </DropdownMenuItem>
                                          )}
                                      </>
                                  ) : null}
                              </RecordActions>
                          ),
                      }),
                  ]
                : []),
        ],
        [
            base,
            t,
            hasDepartments,
            formatDateTime,
            locale,
            onlineSince,
            manage,
            currentUserId,
            trash,
            busy,
            signOut,
            disableUser,
            enableUser,
        ],
    );

    return (
        <Page
            title={trash ? t('Users trash') : t('Users')}
            actions={
                <div className="flex items-center gap-2">
                    {userLimit && userLimit.limit > 0 && !trash ? (
                        <span
                            className={
                                userLimit.used >= userLimit.limit
                                    ? 'text-sm text-amber-700 dark:text-amber-400'
                                    : 'text-sm text-zinc-500 dark:text-zinc-400'
                            }
                        >
                            {t('{used} of {limit} users', { used: userLimit.used, limit: userLimit.limit })}
                        </span>
                    ) : null}
                    {manage && <TrashToggle href={`${base}/users`} trash={trash} params={list.params} />}
                    {manage && !trash && (
                        <Button asChild>
                            <Link href={`${base}/users/create`}>{t('New user')}</Link>
                        </Button>
                    )}
                </div>
            }
        >
            <div className="space-y-2">
                <ListFilters
                    list={list}
                    search="q"
                    searchPlaceholder={t('Name or email starts with…')}
                    fields={{
                        role_id: { label: t('Role'), display: roleName },
                        department_id: { label: t('Department'), display: departmentName },
                        status: {
                            label: t('Status'),
                            display: (value) => t(statusLabels[value] ?? value),
                        },
                        online: { label: t('Activity'), display: () => t('Online now') },
                    }}
                >
                    <FilterField id="role_id" label={t('Role')}>
                        <Combobox
                            id="role_id"
                            className="w-full sm:w-44"
                            clearable
                            placeholder={t('All roles')}
                            options={roles.map((item) => ({
                                value: String(item.id),
                                label: item.name,
                            }))}
                            value={list.values.role_id}
                            onChange={(value) => list.set({ role_id: value })}
                        />
                    </FilterField>
                    {hasDepartments && (
                        <FilterField id="department_id" label={t('Department')}>
                            <Combobox
                                id="department_id"
                                className="w-full sm:w-48"
                                clearable
                                placeholder={t('All departments')}
                                options={departmentOptions(departments)}
                                value={list.values.department_id}
                                onChange={(value) => list.set({ department_id: value })}
                            />
                        </FilterField>
                    )}
                    {!trash && (
                        <FilterField id="status" label={t('Status')}>
                            <Combobox
                                id="status"
                                className="h-8 min-h-8 w-full sm:w-40"
                                clearable
                                placeholder={t('All statuses')}
                                options={[
                                    { value: 'enabled', label: t('Enabled') },
                                    { value: 'disabled', label: t('Disabled') },
                                ]}
                                value={list.values.status}
                                onChange={(status) => list.set({ status })}
                            />
                        </FilterField>
                    )}
                    <FilterField id="online" label={t('Activity')}>
                        <Combobox
                            id="online"
                            className="h-8 min-h-8 w-full sm:w-40"
                            clearable
                            placeholder={t('All users')}
                            options={[{ value: '1', label: t('Online now') }]}
                            value={list.values.online}
                            onChange={(online) => list.set({ online })}
                        />
                    </FilterField>
                </ListFilters>
                <DataTable
                    columns={columns}
                    data={users.data}
                    onRefresh={list.refresh}
                    loading={list.pending}
                    empty={listEmptyMessage(t, list, { trash, empty: t('No users.') })}
                    emptyAction={
                        list.active.length === 0 && !trash && manage ? (
                            <Button asChild size="sm">
                                <Link href={`${base}/users/create`}>{t('New user')}</Link>
                            </Button>
                        ) : undefined
                    }
                />
                <Pagination paginator={users} />
            </div>
        </Page>
    );
}
