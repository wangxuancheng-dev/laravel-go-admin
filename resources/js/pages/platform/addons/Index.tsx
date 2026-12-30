import { Link, router } from '@inertiajs/react';

import { useConfirm } from '@/components/confirm-dialog';
import { Page } from '@/components/page';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useT } from '@/lib/i18n';
import type { PlanAddon } from '@/types';

export default function AddonsIndex({ addons }: { addons: PlanAddon[] }) {
    const t = useT();
    const confirm = useConfirm();

    async function remove(addon: PlanAddon) {
        const ok = await confirm({
            title: t('Delete the add-on "{name}"?', { name: addon.name }),
            confirmLabel: t('Delete'),
            destructive: true,
        });
        if (ok) router.delete(`/platform/addons/${addon.id}`, { preserveScroll: true });
    }

    return (
        <Page
            title={t('Add-ons')}
            actions={
                <Button asChild>
                    <Link href="/platform/addons/create">{t('New add-on')}</Link>
                </Button>
            }
        >
            <Card>
                <CardContent className="overflow-x-auto overscroll-x-contain p-0">
                    <table className="w-full min-w-[40rem] text-sm">
                        <thead>
                            <tr className="text-left text-zinc-500 dark:text-zinc-400">
                                <th className="px-4 py-3">{t('Name')}</th>
                                <th className="px-4 py-3">{t('Slug')}</th>
                                <th className="px-4 py-3">{t('Stripe price ID')}</th>
                                <th className="px-4 py-3">{t('Checkout')}</th>
                                <th className="px-4 py-3" />
                            </tr>
                        </thead>
                        <tbody>
                            {addons.map((addon) => (
                                <tr key={addon.id} className="border-t border-zinc-100 dark:border-zinc-800">
                                    <td className="px-4 py-3">
                                        <Link
                                            href={`/platform/addons/${addon.id}/edit`}
                                            className="font-medium underline-offset-4 hover:underline"
                                        >
                                            {addon.name}
                                        </Link>
                                    </td>
                                    <td className="px-4 py-3 font-mono text-xs">{addon.slug}</td>
                                    <td className="px-4 py-3 font-mono text-xs">{addon.stripe_price}</td>
                                    <td className="px-4 py-3">
                                        {addon.enabled ? (
                                            <Badge variant="success">{t('On sale')}</Badge>
                                        ) : (
                                            <Badge variant="outline">{t('Off')}</Badge>
                                        )}
                                    </td>
                                    <td className="px-4 py-3 text-right">
                                        <Button variant="ghost" size="sm" onClick={() => remove(addon)}>
                                            {t('Delete')}
                                        </Button>
                                    </td>
                                </tr>
                            ))}
                            {addons.length === 0 ? (
                                <tr className="border-t border-zinc-100 dark:border-zinc-800">
                                    <td colSpan={5} className="px-4 py-10 text-center text-zinc-500 dark:text-zinc-400">
                                        {t('No add-ons yet.')}
                                    </td>
                                </tr>
                            ) : null}
                        </tbody>
                    </table>
                </CardContent>
            </Card>
        </Page>
    );
}
