import QRCode from 'qrcode';
import { useEffect, useState } from 'react';

import { cn } from '@/lib/utils';

/**
 * A QR code drawn in the browser. It holds secrets such as an authenticator
 * key, so it never goes to an outside QR service. The white quiet zone keeps
 * it scannable in dark mode.
 */
export function QrCode({ value, label, className }: { value: string; label: string; className?: string }) {
    const [src, setSrc] = useState<string | null>(null);

    useEffect(() => {
        let cancelled = false;
        QRCode.toDataURL(value, { margin: 2, width: 200, errorCorrectionLevel: 'M' })
            .then((url) => {
                if (!cancelled) setSrc(url);
            })
            .catch(() => {
                if (!cancelled) setSrc(null);
            });
        return () => {
            cancelled = true;
        };
    }, [value]);

    if (!src) return null;
    return <img src={src} alt={label} width={200} height={200} className={cn('rounded-md bg-white', className)} />;
}
