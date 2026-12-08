import { useMemo, useState } from 'react';

import { SelectField } from '@/components/form-fields';
import { Page } from '@/components/page';
import { PaymentsNav } from '@/components/payments-nav';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { currencySelectOptions, useCurrencies } from '@/lib/currencies';
import { useT } from '@/lib/i18n';

type Bank = {
    code: string;
    name: string;
    currency: string;
};

export default function BanksIndex({ banks = [] }: { banks?: Bank[] }) {
    const t = useT();
    const currencies = useCurrencies();
    const [currency, setCurrency] = useState('');

    const currencyOptions = useMemo(() => {
        const present = new Set(banks.map((b) => b.currency.trim().toUpperCase()).filter(Boolean));
        const fromList = currencies.filter((c) => present.has(c.code.toUpperCase()));
        if (fromList.length > 0) {
            return currencySelectOptions(fromList, { translate: t });
        }
        return [...present].sort().map((code) => ({ value: code, label: code }));
    }, [banks, currencies, t]);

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
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>{t('Code')}</TableHead>
                                <TableHead>{t('Name')}</TableHead>
                                <TableHead>{t('Currency')}</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {rows.length === 0 ? (
                                <TableRow>
                                    <TableCell colSpan={3} className="text-zinc-500">
                                        {t('No bank codes yet.')}
                                    </TableCell>
                                </TableRow>
                            ) : (
                                rows.map((bank) => (
                                    <TableRow key={`${bank.currency}:${bank.code}`}>
                                        <TableCell className="font-mono text-sm">{bank.code}</TableCell>
                                        <TableCell>{bank.name}</TableCell>
                                        <TableCell>{bank.currency}</TableCell>
                                    </TableRow>
                                ))
                            )}
                        </TableBody>
                    </Table>
                </CardContent>
            </Card>
        </Page>
    );
}
