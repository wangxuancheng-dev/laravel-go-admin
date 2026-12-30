import { router, useForm } from '@inertiajs/react';
import { CheckCircle2, Globe, Star, Trash2 } from 'lucide-react';
import type { FormEvent } from 'react';
import { DomainPurposeSelect } from '@/components/domain-purpose';
import { PageHeader } from '@/components/page-header';
import { FieldError } from '@/components/form-fields';
import { PageTitle } from '@/components/page-title';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useT } from '@/lib/i18n';
import AdminLayout from '@/layouts/AdminLayout';
import type { TenantDomain } from '@/types';

type Props = {
    domains: TenantDomain[];
    limit: number;
    txt_prefix: string;
    cname_target: string;
};

export default function DomainsIndex({ domains, limit, txt_prefix, cname_target }: Props) {
    const t = useT();
    const form = useForm({ host: '' });
    const atLimit = limit > 0 && domains.length >= limit;

    function submit(e: FormEvent) {
        e.preventDefault();
        form.post('/admin/domains', {
            preserveScroll: true,
            onSuccess: () => form.reset(),
        });
    }

    return (
        <AdminLayout>
            <PageTitle title={t('Custom domains')} />
            <PageHeader title={t('Custom domains')} />

            <div className="space-y-6">
                <Card>
                    <CardHeader>
                        <CardTitle className="flex items-center justify-between text-base">
                            <span>{t('Add custom domain')}</span>
                            {limit > 0 && (
                                <span className="text-sm font-normal text-muted-foreground">
                                    {domains.length} / {limit}
                                </span>
                            )}
                        </CardTitle>
                    </CardHeader>
                    <CardContent>
                        <form onSubmit={submit} className="flex flex-col gap-3 sm:flex-row sm:items-end">
                            <div className="w-full space-y-1.5 sm:w-80">
                                <Label htmlFor="host">{t('Domain')}</Label>
                                <Input
                                    id="host"
                                    value={form.data.host}
                                    onChange={(e) => form.setData('host', e.target.value)}
                                    placeholder="app.example.com"
                                    disabled={atLimit || form.processing}
                                />
                                <FieldError message={form.errors.host} />
                            </div>
                            <Button type="submit" disabled={atLimit || form.processing || !form.data.host.trim()}>
                                {t('Add domain')}
                            </Button>
                        </form>
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle className="text-base">{t('Configured domains')}</CardTitle>
                    </CardHeader>
                    <CardContent className="divide-y divide-zinc-200 dark:divide-zinc-800">
                        {cname_target && domains.some((d) => d.purpose) ? (
                            <p className="pb-4 text-xs text-muted-foreground">
                                {t('{host} no longer serves what a domain here is set aside for.', {
                                    host: cname_target,
                                })}
                            </p>
                        ) : null}
                        {domains.length === 0 ? (
                            <p className="py-6 text-center text-sm text-muted-foreground">
                                {t('No custom domains configured.')}
                            </p>
                        ) : (
                            domains.map((domain) => (
                                <div key={domain.id} className="space-y-3 py-4 first:pt-0 last:pb-0">
                                    <div className="flex flex-wrap items-center justify-between gap-3">
                                        <div className="flex flex-wrap items-center gap-2">
                                            <Globe className="h-4 w-4 text-muted-foreground" />
                                            <span className="font-mono text-sm font-medium">{domain.host}</span>
                                            {domain.is_primary && <Badge variant="secondary">{t('Primary')}</Badge>}
                                            <Badge variant={domain.status === 'verified' ? 'default' : 'outline'}>
                                                {domain.status === 'verified' ? t('Verified') : t('Pending')}
                                            </Badge>
                                        </div>
                                        <div className="flex items-center gap-2">
                                            {domain.status !== 'verified' && (
                                                <Button
                                                    size="sm"
                                                    variant="outline"
                                                    onClick={() =>
                                                        router.post(
                                                            `/admin/domains/${domain.id}/verify`,
                                                            {},
                                                            { preserveScroll: true },
                                                        )
                                                    }
                                                >
                                                    <CheckCircle2 className="mr-1.5 h-3.5 w-3.5" />
                                                    {t('Verify DNS')}
                                                </Button>
                                            )}
                                            {domain.status === 'verified' && (
                                                <DomainPurposeSelect
                                                    domain={domain}
                                                    url={`/admin/domains/${domain.id}`}
                                                />
                                            )}
                                            {domain.status === 'verified' && !domain.is_primary && (
                                                <Button
                                                    size="sm"
                                                    variant="outline"
                                                    onClick={() =>
                                                        router.post(
                                                            `/admin/domains/${domain.id}/primary`,
                                                            {},
                                                            { preserveScroll: true },
                                                        )
                                                    }
                                                >
                                                    <Star className="mr-1.5 h-3.5 w-3.5" />
                                                    {t('Set primary')}
                                                </Button>
                                            )}
                                            <Button
                                                size="sm"
                                                variant="ghost"
                                                className="text-destructive hover:text-destructive"
                                                onClick={() =>
                                                    router.delete(`/admin/domains/${domain.id}`, {
                                                        preserveScroll: true,
                                                    })
                                                }
                                            >
                                                <Trash2 className="h-4 w-4" />
                                            </Button>
                                        </div>
                                    </div>

                                    {domain.status !== 'verified' && (
                                        <div className="rounded-md bg-muted/50 p-3 text-xs space-y-1.5">
                                            <p className="font-medium text-foreground">
                                                {t('DNS verification required (TXT or CNAME):')}
                                            </p>
                                            {domain.verification_token && (
                                                <div className="font-mono">
                                                    <span className="text-muted-foreground">TXT </span>
                                                    {txt_prefix}
                                                    {domain.host} → {domain.verification_token}
                                                </div>
                                            )}
                                            {cname_target && (
                                                <div className="font-mono">
                                                    <span className="text-muted-foreground">CNAME </span>
                                                    {domain.host} → {cname_target}
                                                </div>
                                            )}
                                        </div>
                                    )}
                                </div>
                            ))
                        )}
                    </CardContent>
                </Card>
            </div>
        </AdminLayout>
    );
}
