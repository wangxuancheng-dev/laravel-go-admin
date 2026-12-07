import { router, useForm } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useState, type FormEvent } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { DataTable } from '@/components/data-table';
import { SelectField, TextField } from '@/components/form-fields';
import { FilterField, filterSelectClass, ListFilters } from '@/components/list-filters';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';
import { listEmptyMessage, useListQuery } from '@/lib/list-query';
import { useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import type { Paginator } from '@/types';

type Member = {
    id: number;
    name: string;
    phone: string;
    email: string;
    note: string;
    status: string;
};

const column = createColumnHelper<Member>();

const emptyForm = { name: '', phone: '', email: '', note: '', status: 'active' };

export default function Index({
    items,
    q = '',
    status = '',
}: {
    items: Paginator<Member>;
    q?: string;
    status?: string;
}) {
    const t = useT();
    const confirm = useConfirm();
    const canManage = useCan()('members.manage');
    const { busy, confirmThen } = useVisitLock();
    const [editingId, setEditingId] = useState<number | null>(null);
    const form = useForm(emptyForm);
    const list = useListQuery('/members', { q, status });

    const statusOptions = useMemo(
        () => [
            { value: 'active', label: t('Enabled') },
            { value: 'disabled', label: t('Disabled') },
        ],
        [t],
    );

    function resetForm() {
        setEditingId(null);
        form.setData(emptyForm);
        form.clearErrors();
    }

    function startEdit(row: Member) {
        setEditingId(row.id);
        form.setData({
            name: row.name,
            phone: row.phone,
            email: row.email,
            note: row.note,
            status: row.status,
        });
        form.clearErrors();
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!canManage) return;
        const options = { onSuccess: () => resetForm() };
        if (editingId) form.put(`/members/${editingId}`, options);
        else form.post('/members', options);
    }

    const columns = useMemo(
        () => [
            column.accessor('name', { header: t('Name') }),
            column.accessor('phone', {
                header: t('Phone'),
                cell: (info) => info.getValue() || '—',
            }),
            column.accessor('email', {
                header: t('Email'),
                cell: (info) => info.getValue() || '—',
            }),
            column.accessor('status', {
                header: t('Status'),
                cell: (info) => (
                    <Badge variant={info.getValue() === 'active' ? 'success' : 'secondary'}>
                        {info.getValue() === 'active' ? t('Enabled') : t('Disabled')}
                    </Badge>
                ),
            }),
            ...(canManage
                ? [
                      column.display({
                          id: 'actions',
                          header: t('Actions'),
                          cell: ({ row }) => (
                              <div className="flex flex-wrap gap-2">
                                  <Button
                                      size="sm"
                                      variant="outline"
                                      disabled={busy}
                                      onClick={() => startEdit(row.original)}
                                  >
                                      {t('Edit')}
                                  </Button>
                                  <Button
                                      size="sm"
                                      variant="destructive"
                                      disabled={busy}
                                      onClick={() =>
                                          confirmThen(
                                              () =>
                                                  confirm({
                                                      title: t('Delete "{name}"?', { name: row.original.name }),
                                                      confirmLabel: t('Delete'),
                                                      destructive: true,
                                                  }),
                                              (opts) => router.delete(`/members/${row.original.id}`, opts),
                                          )
                                      }
                                  >
                                      {t('Delete')}
                                  </Button>
                              </div>
                          ),
                      }),
                  ]
                : []),
        ],
        [busy, canManage, confirm, confirmThen, t],
    );

    return (
        <Page title={t('Members')}>
            <div className="space-y-6">
                {canManage ? (
                    <Card>
                        <CardHeader>
                            <CardTitle>{editingId ? t('Edit member') : t('Add member')}</CardTitle>
                        </CardHeader>
                        <CardContent>
                            <form className="grid gap-3 sm:grid-cols-2" autoComplete="off" onSubmit={submit}>
                                <TextField
                                    id="name"
                                    label={t('Name')}
                                    required
                                    autoComplete="off"
                                    value={form.data.name}
                                    onChange={(e) => form.setData('name', e.target.value)}
                                    error={form.errors.name}
                                />
                                <TextField
                                    id="phone"
                                    label={t('Phone')}
                                    autoComplete="off"
                                    value={form.data.phone}
                                    onChange={(e) => form.setData('phone', e.target.value)}
                                    error={form.errors.phone}
                                />
                                <TextField
                                    id="email"
                                    label={t('Email')}
                                    type="email"
                                    autoComplete="off"
                                    value={form.data.email}
                                    onChange={(e) => form.setData('email', e.target.value)}
                                    error={form.errors.email}
                                />
                                <SelectField
                                    id="status"
                                    label={t('Status')}
                                    value={form.data.status}
                                    onChange={(value) => form.setData('status', value)}
                                    options={statusOptions}
                                    error={form.errors.status}
                                />
                                <TextField
                                    id="note"
                                    label={t('Notes')}
                                    autoComplete="off"
                                    value={form.data.note}
                                    onChange={(e) => form.setData('note', e.target.value)}
                                    error={form.errors.note}
                                    className="sm:col-span-2"
                                />
                                <div className="flex flex-wrap gap-2 sm:col-span-2">
                                    <Button disabled={form.processing}>{editingId ? t('Save') : t('Create')}</Button>
                                    {editingId ? (
                                        <Button type="button" variant="outline" onClick={resetForm}>
                                            {t('Cancel')}
                                        </Button>
                                    ) : null}
                                </div>
                            </form>
                        </CardContent>
                    </Card>
                ) : null}

                <ListFilters
                    list={list}
                    search="q"
                    searchPlaceholder={t('Name, phone or email starts with…')}
                    fields={{
                        status: {
                            label: t('Status'),
                            display: (value) => (value === 'active' ? t('Enabled') : t('Disabled')),
                        },
                    }}
                >
                    <FilterField id="filter-status" label={t('Status')}>
                        <select
                            id="filter-status"
                            className={filterSelectClass}
                            value={list.values.status}
                            onChange={(e) => list.set({ status: e.target.value })}
                        >
                            <option value="">{t('All statuses')}</option>
                            <option value="active">{t('Enabled')}</option>
                            <option value="disabled">{t('Disabled')}</option>
                        </select>
                    </FilterField>
                </ListFilters>
                <DataTable
                    columns={columns}
                    data={items.data}
                    loading={list.pending}
                    empty={listEmptyMessage(t, list, { empty: t('No members yet.') })}
                />
                <Pagination paginator={items} />
            </div>
        </Page>
    );
}
