import { router, useForm } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useState, type FormEvent } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { DataTable } from '@/components/data-table';
import { PasswordField, SelectField, TextareaField, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { PaymentsNav } from '@/components/payments-nav';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

type CredentialField = {
    key: string;
    label: string;
    secret?: boolean;
    required?: boolean;
    multiline?: boolean;
};

type Credential = {
    id: number;
    name: string;
    provider: string;
    currency: string;
    status: string;
    fields: Record<string, string>;
    secrets_set: string[];
};

type ProviderOption = {
    name: string;
    amount_scale: number;
    capabilities: string[];
    fields: CredentialField[];
};

const columnHelper = createColumnHelper<Credential>();

function emptyFields(defs: CredentialField[] | undefined): Record<string, string> {
    const out: Record<string, string> = {};
    for (const field of defs ?? []) {
        out[field.key] = '';
    }
    return out;
}

type CurrencyOption = { code: string; name: string };

export default function CredentialsIndex({
    credentials = [],
    providers = [],
    currencies = [],
}: {
    credentials?: Credential[];
    providers?: ProviderOption[];
    currencies?: CurrencyOption[];
}) {
    const defaultProvider = providers[0]?.name ?? '';
    const providerByName = useMemo(() => new Map(providers.map((p) => [p.name, p])), [providers]);
    const emptyForm = {
        name: '',
        provider: defaultProvider,
        currency: '',
        fields: emptyFields(providerByName.get(defaultProvider)?.fields),
        status: 'active',
    };
    const t = useT();
    const base = useBase();
    const can = useCan();
    const canManage = can('payments.manage');
    const confirm = useConfirm();
    const { busy, confirmThen } = useVisitLock();
    const [editingId, setEditingId] = useState<number | null>(null);
    const [secretsSet, setSecretsSet] = useState<string[]>([]);
    const form = useForm(emptyForm);

    const activeFields = providerByName.get(form.data.provider)?.fields ?? [];

    function resetForm() {
        setEditingId(null);
        setSecretsSet([]);
        form.setData({
            ...emptyForm,
            provider: defaultProvider,
            fields: emptyFields(providerByName.get(defaultProvider)?.fields),
        });
        form.clearErrors();
    }

    function changeProvider(value: string) {
        form.setData({
            ...form.data,
            provider: value,
            fields: emptyFields(providerByName.get(value)?.fields),
        });
        setSecretsSet([]);
    }

    function setField(key: string, value: string) {
        form.setData('fields', { ...form.data.fields, [key]: value });
    }

    function startEdit(row: Credential) {
        setEditingId(row.id);
        setSecretsSet(row.secrets_set ?? []);
        const defs = providerByName.get(row.provider)?.fields ?? [];
        const fields = emptyFields(defs);
        for (const def of defs) {
            if (def.secret) {
                fields[def.key] = '';
            } else {
                fields[def.key] = row.fields?.[def.key] ?? '';
            }
        }
        form.setData({
            name: row.name,
            provider: row.provider,
            currency: row.currency,
            fields,
            status: row.status,
        });
        form.clearErrors();
    }

    async function destroy(row: Credential) {
        await confirmThen(
            () =>
                confirm({
                    title: t('Delete credential "{name}"?', { name: row.name }),
                    description: t("This can't be undone."),
                    confirmLabel: t('Delete'),
                    destructive: true,
                }),
            (opts) => router.delete(`${base}/payments/credentials/${row.id}`, opts),
        );
    }

    const columns = useMemo(
        () => [
            columnHelper.accessor('name', { header: t('Name') }),
            columnHelper.accessor('provider', {
                header: t('Provider'),
                cell: (info) => <span className="font-mono text-xs">{info.getValue()}</span>,
            }),
            columnHelper.accessor('currency', { header: t('Currency') }),
            columnHelper.accessor('status', {
                header: t('Status'),
                cell: (info) => (
                    <Badge variant={info.getValue() === 'active' ? 'success' : 'secondary'}>
                        {info.getValue() === 'active' ? t('Enabled') : t('Disabled')}
                    </Badge>
                ),
            }),
            ...(canManage
                ? [
                      columnHelper.display({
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
                                      onClick={() => destroy(row.original)}
                                  >
                                      {t('Delete')}
                                  </Button>
                              </div>
                          ),
                      }),
                  ]
                : []),
        ],
        // eslint-disable-next-line react-hooks/exhaustive-deps
        [base, busy, canManage, t],
    );

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!canManage) return;
        const options = { onSuccess: () => resetForm() };
        if (editingId) form.put(`${base}/payments/credentials/${editingId}`, options);
        else form.post(`${base}/payments/credentials`, options);
    }

    const providerOptions = useMemo(() => providers.map((p) => ({ value: p.name, label: p.name })), [providers]);

    const currencyOptions = useMemo(
        () => currencies.map((c) => ({ value: c.code, label: `${c.code} — ${c.name}` })),
        [currencies],
    );

    const statusOptions = useMemo(
        () => [
            { value: 'active', label: t('Enabled') },
            { value: 'disabled', label: t('Disabled') },
        ],
        [t],
    );

    return (
        <Page title={t('Payment credentials')}>
            <PaymentsNav active="credentials" />
            <div className="space-y-6">
                {canManage ? (
                    <Card>
                        <CardHeader>
                            <CardTitle>{editingId ? t('Edit credential') : t('Add credential')}</CardTitle>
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
                                <SelectField
                                    id="provider"
                                    label={t('Provider')}
                                    value={form.data.provider}
                                    onChange={changeProvider}
                                    options={providerOptions}
                                    error={form.errors.provider}
                                />
                                <SelectField
                                    id="currency"
                                    label={t('Currency')}
                                    value={form.data.currency}
                                    onChange={(value) => form.setData('currency', value)}
                                    options={currencyOptions}
                                    allowEmpty
                                    error={form.errors.currency}
                                />
                                <SelectField
                                    id="status"
                                    label={t('Status')}
                                    value={form.data.status}
                                    onChange={(value) => form.setData('status', value)}
                                    options={statusOptions}
                                    error={form.errors.status}
                                />
                                {activeFields.length === 0 ? (
                                    <p className="sm:col-span-2 text-sm text-zinc-500 dark:text-zinc-400">
                                        {t('This provider uses environment credentials.')}
                                    </p>
                                ) : (
                                    activeFields.map((field) => {
                                        const id = `cred-${field.key}`;
                                        const label = t(field.label);
                                        const value = form.data.fields[field.key] ?? '';
                                        const error = form.errors[`fields.${field.key}`];
                                        const secretHint =
                                            field.secret && editingId && secretsSet.includes(field.key)
                                                ? t('Leave blank to keep the current secret.')
                                                : field.key === 'gateway'
                                                  ? t('Provider API base URL.')
                                                  : undefined;
                                        const wide = field.multiline || field.key === 'gateway';
                                        const wrap = wide ? 'sm:col-span-2' : undefined;
                                        if (field.multiline) {
                                            return (
                                                <div key={field.key} className={wrap}>
                                                    <TextareaField
                                                        id={id}
                                                        label={label}
                                                        name={`payment-${field.key}`}
                                                        autoComplete="off"
                                                        required={field.required && !(field.secret && editingId)}
                                                        value={value}
                                                        onChange={(e) => setField(field.key, e.target.value)}
                                                        error={error}
                                                        hint={secretHint}
                                                        rows={4}
                                                        className="font-mono text-xs"
                                                    />
                                                </div>
                                            );
                                        }
                                        if (field.secret) {
                                            return (
                                                <div key={field.key} className={wrap}>
                                                    <PasswordField
                                                        id={id}
                                                        label={label}
                                                        name={`payment-${field.key}`}
                                                        autoComplete="new-password"
                                                        required={field.required && !editingId}
                                                        value={value}
                                                        onChange={(e) => setField(field.key, e.target.value)}
                                                        error={error}
                                                        hint={secretHint}
                                                    />
                                                </div>
                                            );
                                        }
                                        return (
                                            <div key={field.key} className={wrap}>
                                                <TextField
                                                    id={id}
                                                    label={label}
                                                    name={`payment-${field.key}`}
                                                    autoComplete="off"
                                                    required={field.required}
                                                    value={value}
                                                    onChange={(e) => setField(field.key, e.target.value)}
                                                    error={error}
                                                    hint={secretHint}
                                                />
                                            </div>
                                        );
                                    })
                                )}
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

                <DataTable columns={columns} data={credentials} empty={t('No payment credentials yet.')} />
            </div>
        </Page>
    );
}
