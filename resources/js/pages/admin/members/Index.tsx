import { router, useForm } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useState, type FormEvent } from 'react';

import { DataTable } from '@/components/data-table';
import { PasswordField, SelectField, TextField } from '@/components/form-fields';
import { Combobox } from '@/components/combobox';
import { FilterField, ListFilters } from '@/components/list-filters';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { SensitiveValue } from '@/components/sensitive-value';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter, DialogTitle } from '@/components/ui/dialog';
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
    can_sign_in: boolean;
};

const column = createColumnHelper<Member>();

const emptyForm = { name: '', phone: '', email: '', note: '', status: 'active', password: '' };

export default function Index({
    items,
    q = '',
    status = '',
    masked = false,
}: {
    items: Paginator<Member>;
    q?: string;
    status?: string;
    masked?: boolean;
}) {
    const t = useT();
    const canManage = useCan()('members.manage');
    const { busy, confirmThen } = useVisitLock();
    const [formOpen, setFormOpen] = useState(false);
    const [editingId, setEditingId] = useState<number | null>(null);
    const form = useForm(emptyForm);
    const list = useListQuery('/admin/members', { q, status });

    const statusOptions = useMemo(
        () => [
            { value: 'active', label: t('Enabled') },
            { value: 'disabled', label: t('Disabled') },
        ],
        [t],
    );

    function closeForm() {
        setFormOpen(false);
        setEditingId(null);
        form.setData(emptyForm);
        form.clearErrors();
    }

    function openCreate() {
        setEditingId(null);
        form.setData(emptyForm);
        form.clearErrors();
        setFormOpen(true);
    }

    function startEdit(row: Member) {
        setEditingId(row.id);
        form.setData({
            name: row.name,
            phone: row.phone,
            email: row.email,
            note: row.note,
            status: row.status,
            password: '',
        });
        form.clearErrors();
        setFormOpen(true);
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!canManage) return;
        const options = { onSuccess: () => closeForm() };
        if (editingId) form.put(`/admin/members/${editingId}`, options);
        else form.post('/admin/members', options);
    }

    const columns = useMemo(
        () => [
            column.accessor('name', { header: t('Name') }),
            column.accessor('phone', {
                header: t('Phone'),
                cell: ({ row: { original: m } }) =>
                    m.phone ? <SensitiveValue type="member" id={m.id} field="phone" value={m.phone} /> : '—',
            }),
            column.accessor('email', {
                header: t('Email'),
                cell: ({ row: { original: m } }) =>
                    m.email ? <SensitiveValue type="member" id={m.id} field="email" value={m.email} /> : '—',
            }),
            column.accessor('status', {
                header: t('Status'),
                cell: (info) => (
                    <Badge variant={info.getValue() === 'active' ? 'success' : 'secondary'}>
                        {info.getValue() === 'active' ? t('Enabled') : t('Disabled')}
                    </Badge>
                ),
            }),
            column.accessor('can_sign_in', {
                header: t('Sign-in'),
                cell: (info) => (info.getValue() ? t('Yes') : '—'),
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
                                              {
                                                  title: t('Delete "{name}"?', { name: row.original.name }),
                                                  confirmLabel: t('Delete'),
                                                  destructive: true,
                                              },
                                              (opts) => router.delete(`/admin/members/${row.original.id}`, opts),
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
        <Page
            title={t('Members')}
            actions={
                canManage ? (
                    <Button type="button" onClick={openCreate}>
                        {t('Add member')}
                    </Button>
                ) : null
            }
        >
            <div className="space-y-2">
                <ListFilters
                    list={list}
                    search="q"
                    searchPlaceholder={
                        masked
                            ? t('Name starts with…, or a whole phone or email')
                            : t('Name, phone or email starts with…')
                    }
                    fields={{
                        status: {
                            label: t('Status'),
                            display: (value) => (value === 'active' ? t('Enabled') : t('Disabled')),
                        },
                    }}
                >
                    <FilterField id="filter-status" label={t('Status')}>
                        <Combobox
                            id="filter-status"
                            className="h-8 min-h-8 w-full sm:w-40"
                            clearable
                            placeholder={t('All statuses')}
                            options={[
                                { value: 'active', label: t('Enabled') },
                                { value: 'disabled', label: t('Disabled') },
                            ]}
                            value={list.values.status}
                            onChange={(status) => list.set({ status })}
                        />
                    </FilterField>
                </ListFilters>
                <DataTable
                    columns={columns}
                    data={items.data}
                    onRefresh={list.refresh}
                    loading={list.pending}
                    empty={listEmptyMessage(t, list, { empty: t('No members yet.') })}
                />
                <Pagination paginator={items} />
            </div>

            <Dialog open={formOpen} onOpenChange={(open) => !open && closeForm()}>
                <DialogContent className="max-w-lg">
                    <DialogTitle>{editingId ? t('Edit member') : t('Add member')}</DialogTitle>
                    <form className="mt-4 grid gap-3 sm:grid-cols-2" autoComplete="off" onSubmit={submit}>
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
                        <PasswordField
                            id="password"
                            label={editingId ? t('New password') : t('Password')}
                            autoComplete="new-password"
                            value={form.data.password}
                            onChange={(e) => form.setData('password', e.target.value)}
                            error={form.errors.password}
                            className="sm:col-span-2"
                        />
                        <p className="text-muted-foreground text-xs sm:col-span-2">
                            {editingId
                                ? t('Leave blank to keep the current password. Email is required for sign-in.')
                                : t('Optional. Email is required when setting a password for visitor sign-in.')}
                        </p>
                        <DialogFooter className="sm:col-span-2">
                            <Button type="button" variant="outline" onClick={closeForm}>
                                {t('Cancel')}
                            </Button>
                            <Button disabled={form.processing}>{editingId ? t('Save') : t('Create')}</Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>
        </Page>
    );
}
