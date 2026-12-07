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

export default function BanksIndex({ banks = [] }: { banks?: Bank[] }) {
    const t = useT();

    return (
        <Page title={t('Unified bank codes')}>
            <PaymentsNav active="banks" />
            <Card>
                <CardContent className="p-0">
                    {banks.length === 0 ? (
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
                                {banks.map((bank) => (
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
