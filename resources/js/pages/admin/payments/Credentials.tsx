import { router, useForm } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useState, type FormEvent } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { DataTable } from '@/components/data-table';
import { SelectField, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { ParamPairsEditor, type ParamPair } from '@/components/param-pairs-editor';
import { PaymentsNav } from '@/components/payments-nav';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

type Credential = {
    id: number;
    name: string;
    provider: string;
    currency: string;
    status: string;
    gateway: string;
    merchant_sn: string;
    extras: ParamPair[];
};

type ProviderOption = { name: string; amount_scale: number; capabilities: string[] };

const columnHelper = createColumnHelper<Credential>();

export default function CredentialsIndex({
    credentials = [],
    providers = [],
}: {
    credentials?: Credential[];
    providers?: ProviderOption[];
}) {
    const defaultProvider = providers[0]?.name ?? '';
    const emptyForm = {
        name: '',
        provider: defaultProvider,
        currency: '',
        merchant_sn: '',
        api_secret: '',
        gateway: '',
        extras: [{ key: '', value: '' }] as ParamPair[],
        status: 'active',
    };
    const t = useT();
    const base = useBase();
    const can = useCan();
    const canManage = can('payments.manage');
    const confirm = useConfirm();
    const { busy, confirmThen } = useVisitLock();
    const [editingId, setEditingId] = useState<number | null>(null);
    const form = useForm(emptyForm);

    function resetForm() {
        setEditingId(null);
        form.setData({ ...emptyForm, provider: defaultProvider });
        form.clearErrors();
    }

    function startEdit(row: Credential) {
        setEditingId(row.id);
        form.setData({
            name: row.name,
            provider: row.provider,
            currency: row.currency,
            merchant_sn: row.merchant_sn || '',
            api_secret: '',
            gateway: row.gateway || '',
            extras: row.extras?.length ? row.extras : [{ key: '', value: '' }],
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
            columnHelper.accessor('gateway', {
                header: t('Gateway'),
                cell: (info) => <span className="font-mono text-xs break-all">{info.getValue() || '—'}</span>,
            }),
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
                                    onChange={(value) => form.setData('provider', value)}
                                    options={providerOptions}
                                    error={form.errors.provider}
                                />
                                <TextField
                                    id="currency"
                                    label={t('Currency')}
                                    autoComplete="off"
                                    value={form.data.currency}
                                    onChange={(e) => form.setData('currency', e.target.value)}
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
                                <TextField
                                    id="merchant_sn"
                                    label={t('Merchant SN')}
                                    name="payment-merchant-sn"
                                    autoComplete="off"
                                    value={form.data.merchant_sn}
                                    onChange={(e) => form.setData('merchant_sn', e.target.value)}
                                    error={form.errors.merchant_sn}
                                />
                                <TextField
                                    id="api_secret"
                                    label={t('API secret')}
                                    type="password"
                                    name="payment-api-secret"
                                    autoComplete="new-password"
                                    value={form.data.api_secret}
                                    onChange={(e) => form.setData('api_secret', e.target.value)}
                                    error={form.errors.api_secret}
                                    hint={editingId ? t('Leave blank to keep the current secret.') : undefined}
                                />
                                <div className="sm:col-span-2">
                                    <TextField
                                        id="gateway"
                                        label={t('Gateway')}
                                        autoComplete="off"
                                        value={form.data.gateway}
                                        onChange={(e) => form.setData('gateway', e.target.value)}
                                        error={form.errors.gateway}
                                        hint={t('Provider API base URL.')}
                                    />
                                </div>
                                <ParamPairsEditor
                                    id="credential-extras"
                                    label={t('Extra parameters')}
                                    value={form.data.extras}
                                    onChange={(extras) => form.setData('extras', extras)}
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

                <DataTable columns={columns} data={credentials} empty={t('No payment credentials yet.')} />
            </div>
        </Page>
    );
}
