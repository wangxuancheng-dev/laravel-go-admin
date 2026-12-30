import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { splitList } from '@/components/combobox';
import { TextareaField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter, DialogTitle } from '@/components/ui/dialog';
import { useDiscardConfirm } from '@/lib/form-guards';
import { useT } from '@/lib/i18n';
import { useBase } from '@/lib/utils';

export type IpClient = { id: number; name: string; allowed_ips: string };

/** One IP or CIDR per line in the textarea; the server stores them comma-separated. */
export const ipLines = (value: string) => splitList(value).join('\n');
export const ipList = (lines: string) => splitList(lines.replace(/\s+/g, ',')).join(',');

export function AllowedIpsField({
    value,
    onChange,
    error,
}: {
    value: string;
    onChange: (value: string) => void;
    error?: string;
}) {
    const t = useT();
    return (
        <TextareaField
            id="allowed_ips"
            label={t('Allowed IPs')}
            rows={4}
            placeholder={'203.0.113.10\n198.51.100.0/24'}
            value={value}
            onChange={(e) => onChange(e.target.value)}
            hint={t('One IP or CIDR range per line. Leave empty to allow any address.')}
            error={error}
        />
    );
}

export function AllowedIpsDialog({ client, onClose }: { client: IpClient; onClose: () => void }) {
    const t = useT();
    const base = useBase();
    const form = useForm({ allowed_ips: ipLines(client.allowed_ips) });
    const discard = useDiscardConfirm(form.isDirty);
    form.transform((data) => ({ allowed_ips: ipList(data.allowed_ips) }));

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put(`${base}/api-clients/${client.id}`, {
            preserveScroll: true,
            onSuccess: onClose,
        });
    }

    return (
        <Dialog open onOpenChange={(open) => !open && discard(onClose)}>
            <DialogContent aria-describedby={undefined}>
                <DialogTitle>{t('Allowed IPs for "{name}"', { name: client.name })}</DialogTitle>
                <form onSubmit={submit} className="space-y-4">
                    <AllowedIpsField
                        value={form.data.allowed_ips}
                        onChange={(value) => form.setData('allowed_ips', value)}
                        error={form.errors.allowed_ips}
                    />
                    <DialogFooter>
                        <Button type="button" variant="outline" onClick={onClose}>
                            {t('Cancel')}
                        </Button>
                        <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
                    </DialogFooter>
                </form>
            </DialogContent>
        </Dialog>
    );
}
