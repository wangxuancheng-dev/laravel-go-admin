import { router, useForm } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, type FormEvent } from 'react';

import { Combobox } from '@/components/combobox';
import { useConfirm } from '@/components/confirm-dialog';
import { SecretValue } from '@/components/copy-button';
import { DataTable } from '@/components/data-table';
import { FieldError, TextField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Label } from '@/components/ui/label';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';

type Token = {
    id: number;
    name: string;
    last_used_at: string | null;
    expires_at: string | null;
    created_at: string;
};

const columnHelper = createColumnHelper<Token>();

const day = 24 * 3600;
const lifetimes = [
    { days: 0, label: 'Never expires' },
    { days: 1, label: '1 day' },
    { days: 7, label: '7 days' },
    { days: 30, label: '30 days' },
    { days: 90, label: '90 days' },
    { days: 180, label: '180 days' },
    { days: 365, label: '1 year' },
];

export default function ApiTokensIndex({ tokens, plain }: { tokens: Token[]; plain?: string | null }) {
    const t = useT();
    const base = useBase();
    const formatDateTime = useFormatDateTime();
    const confirm = useConfirm();
    const { busy, confirmThen } = useVisitLock();
    const form = useForm({ name: '', expires_in: 30 * day });

    async function revoke(token: Token) {
        await confirmThen(
            () =>
                confirm({
                    title: t('Revoke "{name}"?', { name: token.name }),
                    description: t("Requests with this token are rejected immediately. This can't be undone."),
                    confirmLabel: t('Revoke'),
                    destructive: true,
                }),
            (opts) => router.delete(`${base}/api-tokens/${token.id}`, opts),
        );
    }

    const columns = useMemo(
        () => [
            columnHelper.accessor('name', { header: t('Name') }),
            columnHelper.accessor('created_at', {
                header: t('Created'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            columnHelper.accessor('last_used_at', {
                header: t('Last used'),
                cell: (info) => formatDateTime(info.getValue()),
            }),
            columnHelper.accessor('expires_at', {
                header: t('Expires'),
                cell: (info) => formatDateTime(info.getValue()) || t('Never'),
            }),
            columnHelper.display({
                id: 'actions',
                header: t('Actions'),
                cell: ({ row }) => (
                    <Button size="sm" variant="destructive" disabled={busy} onClick={() => revoke(row.original)}>
                        {t('Revoke')}
                    </Button>
                ),
            }),
        ],
        // eslint-disable-next-line react-hooks/exhaustive-deps
        [base, busy, formatDateTime, t],
    );

    function submit(event: FormEvent) {
        event.preventDefault();
        if (form.processing) return;
        form.post(`${base}/api-tokens`, { onSuccess: () => form.reset() });
    }

    return (
        <Page title={t('API tokens')}>
            <div className="space-y-6">
                {plain ? (
                    <Card className="border-amber-200 bg-amber-50">
                        <CardHeader>
                            <CardTitle>{t('Copy this token now')}</CardTitle>
                            <CardDescription>{t('It will not be shown again.')}</CardDescription>
                        </CardHeader>
                        <CardContent>
                            <SecretValue value={plain} />
                        </CardContent>
                    </Card>
                ) : null}

                <Card>
                    <CardHeader>
                        <CardTitle>{t('Create token')}</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <form className="flex flex-col gap-3 sm:flex-row sm:items-end" onSubmit={submit}>
                            <TextField
                                id="name"
                                label={t('Name')}
                                required
                                value={form.data.name}
                                onChange={(e) => form.setData('name', e.target.value)}
                                error={form.errors.name}
                            />
                            <div className="space-y-2 sm:w-44">
                                <Label htmlFor="expires_in">{t('Expires')}</Label>
                                <Combobox
                                    id="expires_in"
                                    options={lifetimes.map(({ days, label }) => ({
                                        value: String(days * day),
                                        label: t(label),
                                    }))}
                                    value={String(form.data.expires_in)}
                                    onChange={(value) => form.setData('expires_in', Number(value) || 0)}
                                    invalid={Boolean(form.errors.expires_in)}
                                />
                                <FieldError message={form.errors.expires_in} />
                            </div>
                            <Button disabled={form.processing}>{t('Create')}</Button>
                        </form>
                    </CardContent>
                </Card>

                <DataTable columns={columns} data={tokens} />
            </div>
        </Page>
    );
}
