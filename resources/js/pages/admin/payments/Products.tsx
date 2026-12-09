import { router, useForm } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useState, type FormEvent } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { DataTable } from '@/components/data-table';
import { ComboboxField, SelectField, TextField } from '@/components/form-fields';
import { FilterField, filterSelectClass, ListFilters } from '@/components/list-filters';
import { Page } from '@/components/page';
import { ParamPairsEditor, type ParamPair } from '@/components/param-pairs-editor';
import { PaymentsNav } from '@/components/payments-nav';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter, DialogTitle } from '@/components/ui/dialog';
import { Label } from '@/components/ui/label';
import { Switch } from '@/components/ui/switch';
import { currencySelectOptions, useCurrencies } from '@/lib/currencies';
import { useT } from '@/lib/i18n';
import { listEmptyMessage, useListQuery } from '@/lib/list-query';
import { amountRange } from '@/lib/payment-amount';
import { useBase, useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

type Product = {
    id: number;
    name: string;
    provider: string;
    credential_id: number;
    direction: string;
    currency: string;
    pay_method: string;
    account_type: string;
    scope_use: string;
    amount_scale: number;
    min_amount: number;
    max_amount: number;
    requires_bank: boolean;
    param_pairs: ParamPair[];
    status: string;
};

type CredentialOption = { id: number; name: string; provider: string };
type ProviderOption = {
    name: string;
    amount_scale: number;
    capabilities: string[];
    fields?: { key: string; label: string; secret?: boolean; required?: boolean; multiline?: boolean }[];
};

const columnHelper = createColumnHelper<Product>();

export default function ProductsIndex({
    products = [],
    credentials = [],
    providers = [],
    q = '',
    provider = '',
    direction = '',
    scope_use = '',
    status = '',
    currency = '',
}: {
    products?: Product[];
    credentials?: CredentialOption[];
    providers?: ProviderOption[];
    q?: string;
    provider?: string;
    direction?: string;
    scope_use?: string;
    status?: string;
    currency?: string;
}) {
    const defaultProvider = providers[0]?.name ?? '';
    const emptyForm = {
        name: '',
        provider: defaultProvider,
        credential_id: '',
        direction: 'collect',
        currency: '',
        pay_method: '',
        account_type: '',
        scope_use: 'both',
        amount_scale: '',
        min_amount: '',
        max_amount: '',
        requires_bank: false,
        params: [{ key: '', value: '' }] as ParamPair[],
        status: 'active',
    };
    const t = useT();
    const currencies = useCurrencies();
    const base = useBase();
    const can = useCan();
    const canManage = can('payments.manage');
    const confirm = useConfirm();
    const { busy, confirmThen } = useVisitLock();
    const [formOpen, setFormOpen] = useState(false);
    const [editingId, setEditingId] = useState<number | null>(null);
    const form = useForm(emptyForm);
    const list = useListQuery(`${base}/payments/products`, {
        q,
        provider,
        direction,
        scope_use,
        status,
        currency,
    });
    const scaleByProvider = useMemo(() => new Map(providers.map((p) => [p.name, p.amount_scale])), [providers]);

    form.transform((data) => ({
        name: data.name,
        provider: data.provider,
        credential_id: Number(data.credential_id),
        direction: data.direction,
        currency: data.currency,
        pay_method: data.pay_method,
        account_type: data.account_type,
        scope_use: data.scope_use,
        amount_scale: Number(data.amount_scale) || 0,
        min_amount: Number(data.min_amount),
        max_amount: Number(data.max_amount),
        requires_bank: data.requires_bank,
        params: (data.params ?? []).filter((p) => (p?.key ?? '').trim() !== ''),
        status: data.status,
    }));

    const credentialOptions = useMemo(
        () =>
            credentials
                .filter((c) => !form.data.provider || c.provider === form.data.provider)
                .map((c) => ({ value: String(c.id), label: c.name })),
        [credentials, form.data.provider],
    );

    const credentialNames = useMemo(() => new Map(credentials.map((c) => [c.id, c.name])), [credentials]);

    function closeForm() {
        setFormOpen(false);
        setEditingId(null);
        form.setData({ ...emptyForm, provider: defaultProvider });
        form.clearErrors();
    }

    function openCreate() {
        setEditingId(null);
        form.setData({ ...emptyForm, provider: defaultProvider });
        form.clearErrors();
        setFormOpen(true);
    }

    function onProviderChange(value: string) {
        const keepCredential = credentials.some(
            (c) => String(c.id) === form.data.credential_id && c.provider === value,
        );
        form.setData({
            ...form.data,
            provider: value,
            credential_id: keepCredential ? form.data.credential_id : '',
            amount_scale: form.data.amount_scale || String(scaleByProvider.get(value) || ''),
        });
    }

    function startEdit(row: Product) {
        setEditingId(row.id);
        form.setData({
            name: row.name,
            provider: row.provider,
            credential_id: String(row.credential_id),
            direction: row.direction,
            currency: row.currency,
            pay_method: row.pay_method,
            account_type: row.account_type,
            scope_use: row.scope_use,
            amount_scale: String(row.amount_scale),
            min_amount: row.min_amount ? String(row.min_amount) : '',
            max_amount: row.max_amount ? String(row.max_amount) : '',
            requires_bank: row.requires_bank,
            params: row.param_pairs?.length ? row.param_pairs : [{ key: '', value: '' }],
            status: row.status,
        });
        form.clearErrors();
        setFormOpen(true);
    }

    async function destroy(row: Product) {
        await confirmThen(
            () =>
                confirm({
                    title: t('Delete product "{name}"?', { name: row.name }),
                    description: t("This can't be undone."),
                    confirmLabel: t('Delete'),
                    destructive: true,
                }),
            (opts) => router.delete(`${base}/payments/products/${row.id}`, opts),
        );
    }

    const columns = useMemo(
        () => [
            columnHelper.accessor('name', { header: t('Name') }),
            columnHelper.accessor('provider', {
                header: t('Provider'),
                cell: (info) => <span className="font-mono text-xs">{info.getValue()}</span>,
            }),
            columnHelper.accessor('credential_id', {
                header: t('Credential'),
                cell: (info) => credentialNames.get(info.getValue()) ?? `#${info.getValue()}`,
            }),
            columnHelper.accessor('direction', {
                header: t('Direction'),
                cell: (info) => (info.getValue() === 'payout' ? t('Payout') : t('Collect')),
            }),
            columnHelper.accessor('currency', {
                header: t('Currency'),
                cell: ({ row }) => (
                    <>
                        {row.original.currency}
                        <div className="text-xs text-muted-foreground">{amountRange(row.original)}</div>
                    </>
                ),
            }),
            columnHelper.accessor('requires_bank', {
                header: t('Bank selection'),
                cell: (info) => (info.getValue() ? t('Required') : t('Optional')),
            }),
            columnHelper.accessor('scope_use', {
                header: t('Scope'),
                cell: (info) => scopeLabel(t, info.getValue()),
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
        [busy, canManage, credentialNames, t],
    );

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!canManage) return;
        const options = { onSuccess: () => closeForm() };
        if (editingId) form.put(`${base}/payments/products/${editingId}`, options);
        else form.post(`${base}/payments/products`, options);
    }

    const providerOptions = useMemo(() => providers.map((p) => ({ value: p.name, label: p.name })), [providers]);

    const currencyOptions = useMemo(
        () => currencySelectOptions(currencies, { current: form.data.currency, translate: t }),
        [currencies, form.data.currency, t],
    );

    const directionOptions = useMemo(
        () => [
            { value: 'collect', label: t('Collect') },
            { value: 'payout', label: t('Payout') },
        ],
        [t],
    );

    const scopeOptions = useMemo(
        () => [
            { value: 'billing', label: t('Billing only') },
            { value: 'collect', label: t('Collect only') },
            { value: 'both', label: t('Billing and collect') },
        ],
        [t],
    );

    const statusOptions = useMemo(
        () => [
            { value: 'active', label: t('Enabled') },
            { value: 'disabled', label: t('Disabled') },
        ],
        [t],
    );

    return (
        <Page
            title={t('Payment products')}
            actions={
                canManage ? (
                    <Button type="button" onClick={openCreate}>
                        {t('Add product')}
                    </Button>
                ) : null
            }
        >
            <PaymentsNav active="products" />
            <div className="space-y-4">
                <ListFilters
                    list={list}
                    search="q"
                    searchPlaceholder={t('Name starts with…')}
                    fields={{
                        provider: { label: t('Provider') },
                        direction: {
                            label: t('Direction'),
                            display: (value) => (value === 'payout' ? t('Payout') : t('Collect')),
                        },
                        scope_use: { label: t('Scope'), display: (value) => scopeLabel(t, value) },
                        status: {
                            label: t('Status'),
                            display: (value) => (value === 'active' ? t('Enabled') : t('Disabled')),
                        },
                        currency: { label: t('Currency') },
                    }}
                >
                    <FilterField id="filter-provider" label={t('Provider')}>
                        <select
                            id="filter-provider"
                            className={filterSelectClass}
                            value={list.values.provider}
                            onChange={(e) => list.set({ provider: e.target.value })}
                        >
                            <option value="">{t('All providers')}</option>
                            {providers.map((p) => (
                                <option key={p.name} value={p.name}>
                                    {p.name}
                                </option>
                            ))}
                        </select>
                    </FilterField>
                    <FilterField id="filter-direction" label={t('Direction')}>
                        <select
                            id="filter-direction"
                            className={filterSelectClass}
                            value={list.values.direction}
                            onChange={(e) => list.set({ direction: e.target.value })}
                        >
                            <option value="">{t('All directions')}</option>
                            <option value="collect">{t('Collect')}</option>
                            <option value="payout">{t('Payout')}</option>
                        </select>
                    </FilterField>
                    <FilterField id="filter-scope_use" label={t('Scope')}>
                        <select
                            id="filter-scope_use"
                            className={filterSelectClass}
                            value={list.values.scope_use}
                            onChange={(e) => list.set({ scope_use: e.target.value })}
                        >
                            <option value="">{t('All scopes')}</option>
                            <option value="billing">{t('Billing only')}</option>
                            <option value="collect">{t('Collect only')}</option>
                            <option value="both">{t('Billing and collect')}</option>
                        </select>
                    </FilterField>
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
                    <FilterField id="filter-currency" label={t('Currency')}>
                        <select
                            id="filter-currency"
                            className={filterSelectClass}
                            value={list.values.currency}
                            onChange={(e) => list.set({ currency: e.target.value })}
                        >
                            <option value="">{t('All currencies')}</option>
                            {currencies.map((c) => (
                                <option key={c.code} value={c.code}>
                                    {c.code}
                                </option>
                            ))}
                        </select>
                    </FilterField>
                </ListFilters>
                <DataTable
                    columns={columns}
                    data={products}
                    onRefresh={list.refresh}
                    loading={list.pending}
                    empty={listEmptyMessage(t, list, { empty: t('No payment products yet.') })}
                />
            </div>

            <Dialog open={formOpen} onOpenChange={(open) => !open && closeForm()}>
                <DialogContent className="max-h-[90vh] max-w-2xl overflow-y-auto">
                    <DialogTitle>{editingId ? t('Edit product') : t('Add product')}</DialogTitle>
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
                        <SelectField
                            id="provider"
                            label={t('Provider')}
                            value={form.data.provider}
                            onChange={onProviderChange}
                            options={providerOptions}
                            error={form.errors.provider}
                        />
                        <ComboboxField
                            id="credential_id"
                            label={t('Credential')}
                            options={credentialOptions}
                            value={form.data.credential_id}
                            onChange={(value) => form.setData('credential_id', value)}
                            error={form.errors.credential_id}
                        />
                        <SelectField
                            id="direction"
                            label={t('Direction')}
                            value={form.data.direction}
                            onChange={(value) => form.setData('direction', value)}
                            options={directionOptions}
                            error={form.errors.direction}
                        />
                        <SelectField
                            id="currency"
                            label={t('Currency')}
                            value={form.data.currency}
                            onChange={(value) => form.setData('currency', value)}
                            options={currencyOptions}
                            error={form.errors.currency}
                        />
                        <TextField
                            id="pay_method"
                            label={t('Pay method')}
                            autoComplete="off"
                            value={form.data.pay_method}
                            onChange={(e) => form.setData('pay_method', e.target.value)}
                            error={form.errors.pay_method}
                        />
                        <TextField
                            id="account_type"
                            label={t('Account type')}
                            autoComplete="off"
                            value={form.data.account_type}
                            onChange={(e) => form.setData('account_type', e.target.value)}
                            error={form.errors.account_type}
                        />
                        <SelectField
                            id="scope_use"
                            label={t('Scope')}
                            value={form.data.scope_use}
                            onChange={(value) => form.setData('scope_use', value)}
                            options={scopeOptions}
                            hint={
                                form.data.scope_use === 'billing' || form.data.scope_use === 'both'
                                    ? t('Amount and currency must match the plan payment price.')
                                    : undefined
                            }
                            error={form.errors.scope_use}
                        />
                        <TextField
                            id="amount_scale"
                            label={t('Amount scale')}
                            type="number"
                            min={0}
                            autoComplete="off"
                            value={form.data.amount_scale}
                            onChange={(e) => form.setData('amount_scale', e.target.value)}
                            error={form.errors.amount_scale}
                            hint={
                                scaleByProvider.get(form.data.provider)
                                    ? t('Default scale for {provider}: {scale}', {
                                          provider: form.data.provider,
                                          scale: String(scaleByProvider.get(form.data.provider)),
                                      })
                                    : undefined
                            }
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
                            id="min_amount"
                            label={t('Minimum amount')}
                            type="number"
                            min={0}
                            placeholder={t('Unlimited')}
                            value={form.data.min_amount}
                            onChange={(e) => form.setData('min_amount', e.target.value)}
                            error={form.errors.min_amount}
                        />
                        <TextField
                            id="max_amount"
                            label={t('Maximum amount')}
                            type="number"
                            min={0}
                            placeholder={t('Unlimited')}
                            value={form.data.max_amount}
                            onChange={(e) => form.setData('max_amount', e.target.value)}
                            error={form.errors.max_amount}
                        />
                        <p className="text-xs text-muted-foreground sm:col-span-2">
                            {t('Limits use whole currency units. Leave blank or enter 0 for no limit.')}
                        </p>
                        <div className="flex items-center gap-3 sm:col-span-2">
                            <Switch
                                id="requires_bank"
                                checked={form.data.requires_bank}
                                onCheckedChange={(checked) => form.setData('requires_bank', checked)}
                            />
                            <Label htmlFor="requires_bank">{t('Require bank selection')}</Label>
                        </div>
                        <ParamPairsEditor
                            id="product-params"
                            label={t('Extra parameters')}
                            value={form.data.params}
                            onChange={(params) => form.setData('params', params)}
                        />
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

function scopeLabel(t: (text: string) => string, scope: string) {
    if (scope === 'billing') return t('Billing only');
    if (scope === 'collect') return t('Collect only');
    return t('Billing and collect');
}
