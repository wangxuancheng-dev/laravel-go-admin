import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { FieldError, TextareaField, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';
import type { Permission, Role } from '@/types';

export default function RoleForm({ role, permissions }: { role: Role | null; permissions: Permission[] }) {
    const base = useBase();
    const t = useT();
    const title = role ? t('Edit role') : t('New role');
    const isAdmin = role?.slug === 'admin';
    const form = useForm({
        name: role?.name ?? '',
        slug: role?.slug ?? '',
        description: role?.description ?? '',
        permission_ids: role?.permissions?.map(({ id }) => id) ?? [],
    });
    useUnsavedChanges(form.isDirty && !form.processing);
    const groups = Object.entries(Object.groupBy(permissions ?? [], (permission) => permission.group || 'Other'));
    const selected = new Set(form.data.permission_ids);

    function toggle(ids: number[], checked: boolean) {
        const next = new Set(form.data.permission_ids);
        ids.forEach((id) => (checked ? next.add(id) : next.delete(id)));
        form.setData('permission_ids', [...next]);
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        if (role) form.put(`${base}/roles/${role.id}`);
        else form.post(`${base}/roles`);
    }

    return (
        <Page title={title}>
            <Card>
                <CardContent className="p-6">
                    <form className="max-w-3xl space-y-4" onSubmit={submit}>
                        <TextField
                            id="name"
                            label={t('Name')}
                            required
                            value={form.data.name}
                            onChange={(e) => form.setData('name', e.target.value)}
                            error={form.errors.name}
                        />
                        <TextField
                            id="slug"
                            label={t('Slug')}
                            required
                            disabled={isAdmin}
                            value={form.data.slug}
                            onChange={(e) => form.setData('slug', e.target.value)}
                            error={form.errors.slug}
                        />
                        <TextareaField
                            id="description"
                            label={t('Description')}
                            value={form.data.description}
                            onChange={(e) => form.setData('description', e.target.value)}
                            error={form.errors.description}
                        />
                        {isAdmin ? (
                            <p className="rounded-lg bg-zinc-50 px-3 py-2 text-sm text-zinc-600">
                                {t('The admin role always has every permission.')}
                            </p>
                        ) : (
                            <fieldset className="space-y-3">
                                <legend className="text-sm font-medium">{t('Permissions')}</legend>
                                <div className="grid gap-3 md:grid-cols-2">
                                    {groups.map(([group, options = []]) => {
                                        const ids = options.map(({ id }) => id);
                                        const all = ids.every((id) => selected.has(id));
                                        return (
                                            <div key={group} className="rounded-lg border border-zinc-200 p-3">
                                                <label className="flex items-center gap-2 text-sm font-medium">
                                                    <input
                                                        type="checkbox"
                                                        checked={all}
                                                        onChange={(e) => toggle(ids, e.target.checked)}
                                                    />
                                                    {t(group)}
                                                </label>
                                                <div className="mt-2 space-y-1 pl-6">
                                                    {options.map((permission) => (
                                                        <label
                                                            key={permission.id}
                                                            className="flex items-center gap-2 text-sm text-zinc-700"
                                                            title={permission.slug}
                                                        >
                                                            <input
                                                                type="checkbox"
                                                                checked={selected.has(permission.id)}
                                                                onChange={(e) =>
                                                                    toggle([permission.id], e.target.checked)
                                                                }
                                                            />
                                                            {t(permission.name)}
                                                        </label>
                                                    ))}
                                                </div>
                                            </div>
                                        );
                                    })}
                                </div>
                                <FieldError message={form.errors.permission_ids} />
                            </fieldset>
                        )}
                        <div className="flex gap-2">
                            <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                            <Button asChild variant="outline">
                                <Link href={`${base}/roles`}>{t('Cancel')}</Link>
                            </Button>
                        </div>
                    </form>
                </CardContent>
            </Card>
        </Page>
    );
}
