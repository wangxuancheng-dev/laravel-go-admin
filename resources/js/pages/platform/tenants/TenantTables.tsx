import {
    OperationStatusBadge,
    operationDuration,
    operationKindLabels,
    RetryOperationButton,
} from '@/components/tenant-operation';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { formatBytes, useFormatDateTime, useT } from '@/lib/i18n';
import type { BackupPolicy, TenantBackup, TenantOperation } from '@/types';

import type { TenantPage } from './tenant-page';

export function BackupsCard({
    page,
    manage,
    backups,
    policy,
}: {
    page: TenantPage;
    manage: boolean;
    backups: TenantBackup[];
    policy: BackupPolicy;
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const { tenant, path, locked, confirmThen, operate } = page;
    const suspended = tenant.status === 'suspended';
    const summary = [
        t('Stored on the {disk} disk', { disk: policy.disk }),
        policy.keep > 0 ? t('keeping the newest {count}', { count: policy.keep }) : t('keeping all'),
        policy.daily ? t('backed up daily') : t('no daily backup'),
        policy.encrypt ? t('encrypted at rest') : t('not app-encrypted'),
    ].join(t(', '));

    async function restore(backup: TenantBackup) {
        await confirmThen(
            {
                title: t('Restore {backup}?', { backup: backup.name }),
                description: t("All of {name}'s current data is replaced by this backup.", { name: tenant.name }),
                confirmLabel: t('Restore'),
                destructive: true,
            },
            (opts) => operate('restore', backup.name, opts),
        );
    }

    return (
        <Card>
            <CardHeader>
                <CardTitle>{t('Backups')}</CardTitle>
                <CardDescription>{summary}</CardDescription>
            </CardHeader>
            <CardContent>
                {backups.length === 0 ? (
                    <p className="text-sm text-zinc-500 dark:text-zinc-400">{t('No backups yet.')}</p>
                ) : (
                    <div className="overflow-x-auto overscroll-x-contain">
                        <Table containerClassName="overflow-visible">
                            <TableHeader>
                                <TableRow>
                                    <TableHead>{t('Name')}</TableHead>
                                    <TableHead>{t('Size')}</TableHead>
                                    <TableHead>{t('Written')}</TableHead>
                                    {manage && <TableHead />}
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {backups.map((backup) => (
                                    <TableRow key={backup.name}>
                                        <TableCell className="font-mono text-xs">{backup.name}</TableCell>
                                        <TableCell>{formatBytes(backup.size)}</TableCell>
                                        <TableCell>{formatDateTime(backup.created_at)}</TableCell>
                                        {manage && (
                                            <TableCell className="text-right">
                                                <div className="flex justify-end gap-2">
                                                    <Button asChild size="sm" variant="outline">
                                                        <a
                                                            href={`${path}/backups/${encodeURIComponent(backup.name)}/download`}
                                                        >
                                                            {t('Download')}
                                                        </a>
                                                    </Button>
                                                    <Button
                                                        size="sm"
                                                        variant="outline"
                                                        disabled={locked || !suspended}
                                                        title={suspended ? undefined : t('Suspend the tenant first.')}
                                                        onClick={() => restore(backup)}
                                                    >
                                                        {t('Restore')}
                                                    </Button>
                                                </div>
                                            </TableCell>
                                        )}
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </div>
                )}
            </CardContent>
        </Card>
    );
}

export function OperationsCard({
    operations,
    manage,
    locked,
}: {
    operations: TenantOperation[];
    manage: boolean;
    locked: boolean;
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();

    return (
        <Card>
            <CardHeader>
                <CardTitle>{t('Operations')}</CardTitle>
            </CardHeader>
            <CardContent>
                {operations.length === 0 ? (
                    <p className="text-sm text-zinc-500 dark:text-zinc-400">{t('No operations yet.')}</p>
                ) : (
                    <div className="overflow-x-auto overscroll-x-contain">
                        <Table containerClassName="overflow-visible">
                            <TableHeader>
                                <TableRow>
                                    <TableHead>{t('Operation')}</TableHead>
                                    <TableHead>{t('Status')}</TableHead>
                                    <TableHead>{t('By')}</TableHead>
                                    <TableHead>{t('Queued')}</TableHead>
                                    <TableHead>{t('Finished')}</TableHead>
                                    <TableHead>{t('Duration')}</TableHead>
                                    <TableHead>{t('Result')}</TableHead>
                                    {manage && <TableHead />}
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {operations.map((op) => (
                                    <TableRow key={op.id}>
                                        <TableCell>{t(operationKindLabels[op.kind])}</TableCell>
                                        <TableCell>
                                            <OperationStatusBadge status={op.status} />
                                        </TableCell>
                                        <TableCell>{op.operator_name || t('System')}</TableCell>
                                        <TableCell>{formatDateTime(op.created_at)}</TableCell>
                                        <TableCell>{formatDateTime(op.finished_at)}</TableCell>
                                        <TableCell>{operationDuration(op, t)}</TableCell>
                                        <TableCell className="max-w-md text-xs break-words">
                                            {op.message || '-'}
                                        </TableCell>
                                        {manage && (
                                            <TableCell className="text-right">
                                                {!locked && <RetryOperationButton operation={op} />}
                                            </TableCell>
                                        )}
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </div>
                )}
            </CardContent>
        </Card>
    );
}
