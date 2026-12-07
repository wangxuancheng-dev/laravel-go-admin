import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { FieldError, RadioField, TextareaField, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from '@/components/ui/accordion';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import { dataScopeLabels } from '@/lib/departments';
import { useUnsavedChanges } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';
import type { DataScope, Permission, Role } from '@/types';

export default function RoleForm({
    role,
    permissions,
    data_scopes,
}: {
    role: Role | null;
    permissions: Permission[];
    data_scopes?: DataScope[] | null;
}) {
    const base = useBase();
    const t = useT();
    const title = role ? t('Edit role') : t('New role');
    const isAdmin = role?.slug === 'admin';
    const form = useForm({
        name: role?.name ?? '',
        slug: role?.slug ?? '',
        description: role?.description ?? '',
        data_scope: role?.data_scope ?? 'all',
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
                        {data_scopes && !isAdmin && (
                            <RadioField
                                id="data_scope"
                                label={t('Data scope')}
                                value={form.data.data_scope}
                                onChange={(value) => form.setData('data_scope', value as DataScope)}
                                options={[...data_scopes].reverse().map((scope) => ({
                                    value: scope,
                                    label: t(dataScopeLabels[scope]),
                                }))}
                                hint={t(
                                    'Whose users, articles and tasks people with this role see. Everyone sees their own; with several roles, the widest scope applies.',
                                )}
                                error={form.errors.data_scope}
                            />
                        )}
                        {isAdmin ? (
                            <p className="rounded-lg bg-zinc-50 dark:bg-zinc-900 px-3 py-2 text-sm text-zinc-600 dark:text-zinc-400">
                                {t('The admin role always has every permission.')}
                            </p>
                        ) : (
                            <fieldset className="space-y-3">
                                <legend className="text-sm font-medium">{t('Permissions')}</legend>
                                <Accordion
                                    type="multiple"
                                    defaultValue={groups.map(([group]) => group)}
                                    className="rounded-lg border border-zinc-200 dark:border-zinc-800 px-3"
                                >
                                    {groups.map(([group, options = []]) => {
                                        const ids = options.map(({ id }) => id);
                                        const all = ids.every((id) => selected.has(id));
                                        return (
                                            <AccordionItem key={group} value={group} className="last:border-b-0">
                                                <AccordionTrigger className="hover:no-underline">
                                                    <span className="flex items-center gap-2 font-medium">
                                                        <Checkbox
                                                            checked={all}
                                                            onCheckedChange={(checked) => toggle(ids, checked === true)}
                                                            onClick={(event) => event.stopPropagation()}
                                                            onPointerDown={(event) => event.stopPropagation()}
                                                        />
                                                        {t(group)}
                                                    </span>
                                                </AccordionTrigger>
                                                <AccordionContent>
                                                    <div className="space-y-2 pl-6">
                                                        {options.map((permission) => (
                                                            <label
                                                                key={permission.id}
                                                                className="flex items-center gap-2 text-sm text-zinc-700 dark:text-zinc-300"
                                                                title={permission.slug}
                                                            >
                                                                <Checkbox
                                                                    checked={selected.has(permission.id)}
                                                                    onCheckedChange={(checked) =>
                                                                        toggle([permission.id], checked === true)
                                                                    }
                                                                />
                                                                {t(permission.name)}
                                                            </label>
                                                        ))}
                                                    </div>
                                                </AccordionContent>
                                            </AccordionItem>
                                        );
                                    })}
                                </Accordion>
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
