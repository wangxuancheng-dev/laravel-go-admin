import { useMemo, useState } from 'react';

import { SelectField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { PaymentsNav } from '@/components/payments-nav';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useT } from '@/lib/i18n';

type Bank = {
    code: string;
    name: string;
    currency: string;
};

type CurrencyOption = { code: string; name: string };

export default function BanksIndex({ banks = [], currencies = [] }: { banks?: Bank[]; currencies?: CurrencyOption[] }) {
    const t = useT();
    const [currency, setCurrency] = useState('');

    const currencyOptions = useMemo(() => {
        const present = new Set(banks.map((b) => b.currency.trim().toUpperCase()).filter(Boolean));
        const fromList = currencies.filter((c) => present.has(c.code.toUpperCase()));
        if (fromList.length > 0) {
            return fromList.map((c) => ({ value: c.code, label: `${c.code} — ${c.name}` }));
        }
        return [...present].sort().map((code) => ({ value: code, label: code }));
    }, [banks, currencies]);

    const rows = useMemo(() => {
        if (!currency) return banks;
        return banks.filter((bank) => bank.currency.toUpperCase() === currency);
    }, [banks, currency]);

    return (
        <Page title={t('Bank codes')}>
            <PaymentsNav active="banks" />
            <div className="mb-4 max-w-xs">
                <SelectField
                    id="bank-currency"
                    label={t('Currency')}
                    value={currency}
                    onChange={setCurrency}
                    options={currencyOptions}
                    allowEmpty
                />
            </div>
            <Card>
                <CardContent className="p-0">
                    {rows.length === 0 ? (
                        <p className="p-6 text-sm text-zinc-500 dark:text-zinc-400">{t('No bank codes.')}</p>
                    ) : (
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>{t('Code')}</TableHead>
                                    <TableHead>{t('Name')}</TableHead>
                                    <TableHead>{t('Currency')}</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {rows.map((bank) => (
                                    <TableRow key={bank.code}>
                                        <TableCell className="font-mono text-xs">{bank.code}</TableCell>
                                        <TableCell>{bank.name}</TableCell>
                                        <TableCell>{bank.currency || '—'}</TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    )}
                </CardContent>
            </Card>
        </Page>
    );
}
