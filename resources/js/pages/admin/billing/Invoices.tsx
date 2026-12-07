import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useFormatDateTime, useLocale, useT } from '@/lib/i18n';

type Invoice = {
    id: string;
    number: string;
    status: string;
    currency: string;
    amount: number;
    created_at: string;
    hosted_url: string;
    pdf_url: string;
};

function useFormatMoney() {
    const locale = useLocale();
    return (amount: number, currency: string) => {
        const format = new Intl.NumberFormat(locale === 'zh' ? 'zh-CN' : 'en-US', {
            style: 'currency',
            currency: currency.toUpperCase(),
        });
        // Stripe amounts are in the currency's smallest unit (cents, or yen as-is).
        return format.format(amount / 10 ** (format.resolvedOptions().maximumFractionDigits ?? 2));
    };
}

function statusLabel(t: ReturnType<typeof useT>, status: string) {
    switch (status) {
        case 'paid':
            return t('Paid');
        case 'open':
            return t('Unpaid');
        case 'draft':
            return t('Draft');
        case 'void':
            return t('Void');
        case 'uncollectible':
            return t('Uncollectible');
        default:
            return status;
    }
}

export default function BillingInvoices({ invoices, load_failed }: { invoices: Invoice[]; load_failed: boolean }) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const formatMoney = useFormatMoney();

    return (
        <Page title={t('Invoices')}>
            <Card>
                <CardContent className="overflow-x-auto overscroll-x-contain p-0">
                    <table className="w-full min-w-[40rem] text-sm">
                        <thead>
                            <tr className="text-left text-zinc-500 dark:text-zinc-400">
                                <th className="px-4 py-3">{t('Number')}</th>
                                <th className="px-4 py-3">{t('Date')}</th>
                                <th className="px-4 py-3">{t('Status')}</th>
                                <th className="px-4 py-3 text-right">{t('Amount')}</th>
                                <th className="px-4 py-3" />
                            </tr>
                        </thead>
                        <tbody>
                            {invoices.length === 0 ? (
                                <tr className="border-t border-zinc-100 dark:border-zinc-800">
                                    <td colSpan={5} className="px-4 py-6 text-center text-zinc-500">
                                        {load_failed ? t("Couldn't load invoices from Stripe.") : t('No invoices yet.')}
                                    </td>
                                </tr>
                            ) : null}
                            {invoices.map((invoice) => (
                                <tr key={invoice.id} className="border-t border-zinc-100 dark:border-zinc-800">
                                    <td className="px-4 py-3 font-mono text-xs">{invoice.number || invoice.id}</td>
                                    <td className="px-4 py-3">{formatDateTime(invoice.created_at)}</td>
                                    <td className="px-4 py-3">
                                        <Badge variant={invoice.status === 'paid' ? 'success' : 'outline'}>
                                            {statusLabel(t, invoice.status)}
                                        </Badge>
                                    </td>
                                    <td className="px-4 py-3 text-right tabular-nums">
                                        {formatMoney(invoice.amount, invoice.currency)}
                                    </td>
                                    <td className="space-x-2 px-4 py-3 text-right">
                                        {invoice.hosted_url ? (
                                            <Button asChild variant="ghost" size="sm">
                                                <a href={invoice.hosted_url} target="_blank" rel="noreferrer">
                                                    {t('View')}
                                                </a>
                                            </Button>
                                        ) : null}
                                        {invoice.pdf_url ? (
                                            <Button asChild variant="ghost" size="sm">
                                                <a href={invoice.pdf_url} target="_blank" rel="noreferrer">
                                                    PDF
                                                </a>
                                            </Button>
                                        ) : null}
                                    </td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                </CardContent>
            </Card>
        </Page>
    );
}
