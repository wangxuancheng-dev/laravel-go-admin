import { Link, router, useForm } from '@inertiajs/react';
import { Network, Pencil, Plus, Trash2 } from 'lucide-react';
import { useState, type FormEvent } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { EmptyState } from '@/components/empty-state';
import { SelectField, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Dialog, DialogContent, DialogFooter, DialogTitle } from '@/components/ui/dialog';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { departmentOptions, departmentRows } from '@/lib/departments';
import { useDiscardConfirm } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useCan } from '@/lib/utils';
import type { Department } from '@/types';

// Radix selects can't hold an empty value, so the top level has its own.
const topLevel = 'top';

type Editing = { department: Department | null; parentId: number | null };

export default function DepartmentsIndex({ departments }: { departments: Department[] }) {
    const t = useT();
    const can = useCan();
    const confirm = useConfirm();
    const canManage = can('departments.manage');
    const [editing, setEditing] = useState<Editing | null>(null);
    const rows = departmentRows(departments);

    async function destroy(department: Department) {
        const ok = await confirm({
            title: t('Delete department "{name}"?', { name: department.name }),
            confirmLabel: t('Delete'),
            destructive: true,
        });
        if (ok) router.delete(`/admin/departments/${department.id}`, { preserveScroll: true });
    }

    const add = (parentId: number | null) => setEditing({ department: null, parentId });

    return (
        <Page
            title={t('Departments')}
            actions={
                canManage && (
                    <Button onClick={() => add(null)}>
                        <Plus className="h-4 w-4" />
                        {t('New department')}
                    </Button>
                )
            }
        >
            {rows.length === 0 ? (
                <EmptyState
                    icon={Network}
                    title={t('No departments.')}
                    action={
                        canManage && (
                            <Button size="sm" onClick={() => add(null)}>
                                {t('New department')}
                            </Button>
                        )
                    }
                />
            ) : (
                <Card>
                    <CardContent className="p-0">
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>{t('Name')}</TableHead>
                                    <TableHead className="w-24 text-right">{t('Users')}</TableHead>
                                    {canManage && <TableHead className="w-40 text-right">{t('Actions')}</TableHead>}
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {rows.map(({ department, depth }) => (
                                    <TableRow key={department.id}>
                                        <TableCell>
                                            <span className="font-medium" style={{ paddingLeft: `${depth * 1.5}rem` }}>
                                                {department.name}
                                            </span>
                                        </TableCell>
                                        <TableCell className="text-right tabular-nums">
                                            <Link
                                                href={`/admin/users?department_id=${department.id}`}
                                                className="underline-offset-4 hover:underline"
                                            >
                                                {department.users_count ?? 0}
                                            </Link>
                                        </TableCell>
                                        {canManage && (
                                            <TableCell className="text-right">
                                                <div className="flex justify-end gap-1">
                                                    <Button
                                                        variant="ghost"
                                                        size="icon"
                                                        title={t('Add sub-department')}
                                                        aria-label={t('Add sub-department')}
                                                        onClick={() => add(department.id)}
                                                    >
                                                        <Plus className="h-4 w-4" />
                                                    </Button>
                                                    <Button
                                                        variant="ghost"
                                                        size="icon"
                                                        title={t('Edit')}
                                                        aria-label={t('Edit')}
                                                        onClick={() =>
                                                            setEditing({ department, parentId: department.parent_id })
                                                        }
                                                    >
                                                        <Pencil className="h-4 w-4" />
                                                    </Button>
                                                    <Button
                                                        variant="ghost"
                                                        size="icon"
                                                        title={t('Delete')}
                                                        aria-label={t('Delete')}
                                                        onClick={() => destroy(department)}
                                                    >
                                                        <Trash2 className="h-4 w-4" />
                                                    </Button>
                                                </div>
                                            </TableCell>
                                        )}
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            {editing && (
                <DepartmentDialog
                    key={editing.department?.id ?? `new-${editing.parentId}`}
                    departments={departments}
                    editing={editing}
                    onClose={() => setEditing(null)}
                />
            )}
        </Page>
    );
}

function DepartmentDialog({
    departments,
    editing,
    onClose,
}: {
    departments: Department[];
    editing: Editing;
    onClose: () => void;
}) {
    const t = useT();
    const { department, parentId } = editing;
    const form = useForm({
        name: department?.name ?? '',
        parent: parentId === null ? topLevel : String(parentId),
        position: String(department?.position ?? 0),
    });
    const discard = useDiscardConfirm(form.isDirty);
    form.transform((data) => ({
        name: data.name,
        parent_id: data.parent === topLevel ? null : Number(data.parent),
        position: Number(data.position) || 0,
    }));
    // A department can't move under itself or anything below it.
    const parents = [
        { value: topLevel, label: t('None (top level)') },
        ...departmentOptions(departments, (d) => department !== null && d.path.startsWith(department.path)),
    ];

    function submit(event: FormEvent) {
        event.preventDefault();
        const options = { preserveScroll: true, onSuccess: onClose };
        if (department) form.put(`/admin/departments/${department.id}`, options);
        else form.post('/admin/departments', options);
    }

    return (
        <Dialog open onOpenChange={(open) => !open && discard(onClose)}>
            <DialogContent aria-describedby={undefined}>
                <DialogTitle>{department ? t('Edit department') : t('New department')}</DialogTitle>
                <form onSubmit={submit} className="space-y-4">
                    <TextField
                        id="name"
                        label={t('Name')}
                        required
                        autoFocus
                        maxLength={100}
                        value={form.data.name}
                        onChange={(e) => form.setData('name', e.target.value)}
                        error={form.errors.name}
                    />
                    <SelectField
                        id="parent"
                        label={t('Parent department')}
                        value={form.data.parent}
                        onChange={(value) => form.setData('parent', value)}
                        options={parents}
                        error={(form.errors as Record<string, string>).parent_id}
                    />
                    <TextField
                        id="position"
                        label={t('Order')}
                        type="number"
                        min={0}
                        value={form.data.position}
                        onChange={(e) => form.setData('position', e.target.value)}
                        hint={t('Lower numbers come first among departments with the same parent.')}
                        error={form.errors.position}
                    />
                    <DialogFooter>
                        <Button type="button" variant="outline" onClick={onClose}>
                            {t('Cancel')}
                        </Button>
                        <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                    </DialogFooter>
                </form>
            </DialogContent>
        </Dialog>
    );
}
