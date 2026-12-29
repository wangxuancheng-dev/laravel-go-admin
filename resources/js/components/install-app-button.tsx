import { usePage } from '@inertiajs/react';
import { Download } from 'lucide-react';
import { useState } from 'react';

import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { useT } from '@/lib/i18n';
import { promptInstall, useDeviceStores, useInstallMethod } from '@/lib/install-app';
import { useMemberApp } from '@/lib/member-app';
import type { SharedProps } from '@/types';

/**
 * Offers the workspace's own app where a store has it for this device, else adds the site to
 * the home screen; absent inside the app, and where the browser can't add it or already has.
 */
export function InstallAppButton({ size }: { size?: 'sm' | 'lg' }) {
    const t = useT();
    const method = useInstallMethod();
    const [open, setOpen] = useState(false);
    const inApp = useMemberApp();
    const { app_stores } = usePage<SharedProps>().props;
    const deviceStores = useDeviceStores();
    if (inApp) return null;
    const names = { ios: 'App Store', google: 'Google Play', china: t('Android in mainland China') };
    const stores = (deviceStores ?? []).flatMap((store) => {
        const url = app_stores?.[store]?.url;
        return url ? [{ url, name: names[store] }] : [];
    });
    if (stores.length === 1) {
        return (
            <Button asChild variant="outline" size={size}>
                <a href={stores[0].url}>
                    <Download /> {t('Download the app')}
                </a>
            </Button>
        );
    }
    if (stores.length > 1) {
        return (
            <DropdownMenu>
                <DropdownMenuTrigger asChild>
                    <Button variant="outline" size={size}>
                        <Download /> {t('Download the app')}
                    </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent>
                    {stores.map(({ url, name }) => (
                        <DropdownMenuItem key={url} asChild>
                            <a href={url}>{name}</a>
                        </DropdownMenuItem>
                    ))}
                </DropdownMenuContent>
            </DropdownMenu>
        );
    }
    if (!method) return null;
    return (
        <>
            <Button variant="outline" size={size} onClick={method === 'prompt' ? promptInstall : () => setOpen(true)}>
                <Download /> {t('Add to home screen')}
            </Button>
            <Dialog open={open} onOpenChange={setOpen}>
                <DialogContent>
                    <DialogTitle>{t('Add to home screen')}</DialogTitle>
                    <DialogDescription>
                        {t('Tap the Share button in your browser, choose “Add to Home Screen”, then tap Add.')}
                    </DialogDescription>
                </DialogContent>
            </Dialog>
        </>
    );
}
