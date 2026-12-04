import { Link, router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useState, type FormEvent } from 'react';

import { DataTable } from '@/components/data-table';
import { RecordActions } from '@/components/record-actions';
import { TrashToggle } from '@/components/trash-toggle';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Page } from '@/components/page';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';
import type { Role } from '@/types';

const columnHelper = createColumnHelper<Role>();

export default function RolesIndex({ roles, trash = false, q = '' }: { roles: Role[]; trash?: boolean; q?: string }) {
    const base = useBase();
    const t = useT();
    const manage = useCan()('roles.manage');
    const [search, setSearch] = useState(q);
    const filtered = Boolean(q);

    const filterParams = useMemo(() => ({ q: search.trim() || undefined }), [search]);

    const columns = useMemo(
        () => [
            columnHelper.accessor('id', { header: t('ID') }),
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

    function applyFilter(event: FormEvent) {
        event.preventDefault();
        router.get(
            `${base}/roles`,
            { q: search.trim() || undefined, trash: trash || undefined },
            { preserveState: true },
        );
    }

    function clearFilter() {
        setSearch('');
        router.get(`${base}/roles`, { trash: trash || undefined }, { preserveState: true });
    }

    return (
        <Page
            title={trash ? t('Roles trash') : t('Roles')}
            actions={
                <div className="flex gap-2">
                    {manage && <TrashToggle href={`${base}/roles`} trash={trash} params={filterParams} />}
                    {manage && !trash && (
                        <Button asChild>
                            <Link href={`${base}/roles/create`}>{t('New role')}</Link>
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
                            placeholder={t('Name or slug')}
                            className="w-56"
                        />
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
                    data={roles}
                    empty={
                        filtered ? t('No results match your filters.') : trash ? t('Trash is empty.') : t('No roles.')
                    }
                />
            </div>
        </Page>
    );
}
