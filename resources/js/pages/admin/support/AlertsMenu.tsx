import { Bell, BellOff } from 'lucide-react';
import { useState } from 'react';

import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { Switch } from '@/components/ui/switch';
import { canNotify, type AlertPrefs } from '@/lib/chat-alerts';
import { useT } from '@/lib/i18n';

/** The desk's sound and desktop-notice switches, for this browser. */
export function AlertsMenu({ prefs, onChange }: { prefs: AlertPrefs; onChange: (prefs: AlertPrefs) => void }) {
    const t = useT();
    const [blocked, setBlocked] = useState(false);
    const muted = !prefs.sound && !prefs.desktop;

    async function setDesktop(on: boolean) {
        if (!on) return onChange({ ...prefs, desktop: false });
        const permission = canNotify()
            ? Notification.permission === 'default'
                ? await Notification.requestPermission()
                : Notification.permission
            : 'denied';
        setBlocked(permission !== 'granted');
        onChange({ ...prefs, desktop: permission === 'granted' });
    }

    return (
        <Popover>
            <PopoverTrigger asChild>
                <Button variant="outline" size="icon" aria-label={t('Alerts')}>
                    {muted ? <BellOff className="size-4" /> : <Bell className="size-4" />}
                </Button>
            </PopoverTrigger>
            <PopoverContent align="end" className="w-64 space-y-3 p-3">
                <div className="flex items-center justify-between gap-3">
                    <Label htmlFor="alert_sound">{t('Sound')}</Label>
                    <Switch
                        id="alert_sound"
                        checked={prefs.sound}
                        onCheckedChange={(sound) => onChange({ ...prefs, sound })}
                    />
                </div>
                <div className="flex items-center justify-between gap-3">
                    <Label htmlFor="alert_desktop">{t('Desktop notifications')}</Label>
                    <Switch id="alert_desktop" checked={prefs.desktop} onCheckedChange={setDesktop} />
                </div>
                {blocked ? (
                    <p className="text-xs text-amber-700 dark:text-amber-400">
                        {t(
                            "This browser blocks notifications for this site. Allow them in the browser's site settings.",
                        )}
                    </p>
                ) : null}
            </PopoverContent>
        </Popover>
    );
}
