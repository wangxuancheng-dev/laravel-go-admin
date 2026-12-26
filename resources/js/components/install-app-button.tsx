import { Download } from 'lucide-react';
import { useState } from 'react';

import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';
import { useT } from '@/lib/i18n';
import { promptInstall, useInstallMethod } from '@/lib/install-app';

/** Adds the workspace's site to the home screen; absent where the browser can't, or already has. */
export function InstallAppButton({ size }: { size?: 'sm' | 'lg' }) {
    const t = useT();
    const method = useInstallMethod();
    const [open, setOpen] = useState(false);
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
