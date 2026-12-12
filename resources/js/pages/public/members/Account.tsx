import { Head, router, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { AuthNotice } from '@/components/auth-notice';
import { AuthShell } from '@/components/auth-shell';
import { PasswordField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';

type Member = {
    id: number;
    name: string;
    email: string;
    phone: string;
};

type Order = {
    number: string;
    status: string;
    amount: number;
    currency: string;
    product: string;
    paid_at: string | null;
    created_at: string;
};

type Form = {
    name: string;
    current_password: string;
    password: string;
    password_confirmation: string;
};

function productLabel(raw: string): string {
    try {
        const parsed = JSON.parse(raw) as { name?: string; quantity?: number };
        if (!parsed.name) return raw;
        if (parsed.quantity && parsed.quantity > 1) return `${parsed.name} × ${parsed.quantity}`;
        return parsed.name;
    } catch {
        return raw;
    }
}

function money(amount: number, currency: string): string {
    return `${amount.toLocaleString()} ${currency.toUpperCase()}`;
}

export default function MemberAccount({ member, orders = [] }: { member: Member; orders?: Order[] }) {
    const t = useT();
    const form = useForm<Form>({
        name: member.name,
        current_password: '',
        password: '',
        password_confirmation: '',
    });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put('/members/account', {
            onSuccess: () =>
                form.setData({
                    name: form.data.name,
                    current_password: '',
                    password: '',
                    password_confirmation: '',
                }),
        });
    }

    return (
        <AuthShell>
            <Head title={t('My account')} />
            <AuthNotice />
            <div className="mb-6 flex items-center justify-between gap-3">
                <h1 className="text-xl font-semibold tracking-tight">{t('My account')}</h1>
                <Button type="button" variant="outline" size="sm" onClick={() => router.post('/members/logout')}>
                    {t('Sign out')}
                </Button>
            </div>
            <p className="mb-4 text-sm text-muted-foreground">{member.email}</p>
            <form className="grid gap-4" onSubmit={submit} autoComplete="off">
                <TextField
                    id="name"
                    label={t('Name')}
                    required
                    autoComplete="name"
                    value={form.data.name}
                    onChange={(e) => form.setData('name', e.target.value)}
                    error={form.errors.name}
                />
                <PasswordField
                    id="current_password"
                    label={t('Current password')}
                    autoComplete="current-password"
                    value={form.data.current_password}
                    onChange={(e) => form.setData('current_password', e.target.value)}
                    error={form.errors.current_password}
                />
                <PasswordField
                    id="password"
                    label={t('New password')}
                    autoComplete="new-password"
                    value={form.data.password}
                    onChange={(e) => form.setData('password', e.target.value)}
                    error={form.errors.password}
                />
                <PasswordField
                    id="password_confirmation"
                    label={t('Confirm password')}
                    autoComplete="new-password"
                    value={form.data.password_confirmation}
                    onChange={(e) => form.setData('password_confirmation', e.target.value)}
                    error={form.errors.password_confirmation}
                />
                <Button type="submit" disabled={form.processing} className="w-full">
                    {t('Save')}
                </Button>
            </form>

            <section className="mt-10">
                <h2 className="mb-3 text-base font-semibold tracking-tight">{t('Orders')}</h2>
                {orders.length === 0 ? (
                    <p className="text-sm text-muted-foreground">{t('No orders.')}</p>
                ) : (
                    <ul className="divide-y divide-border rounded-lg border">
                        {orders.map((order) => (
                            <li
                                key={order.number}
                                className="flex flex-col gap-1 px-3 py-3 text-sm sm:flex-row sm:items-center sm:justify-between"
                            >
                                <div>
                                    <p className="font-medium">{productLabel(order.product)}</p>
                                    <p className="text-muted-foreground">{order.number}</p>
                                </div>
                                <div className="sm:text-right">
                                    <p>{money(order.amount, order.currency)}</p>
                                    <p className="text-muted-foreground">{t(order.status)}</p>
                                </div>
                            </li>
                        ))}
                    </ul>
                )}
            </section>
        </AuthShell>
    );
}
