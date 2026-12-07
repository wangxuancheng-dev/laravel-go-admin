import { useCallback, useState } from 'react';
import Cropper, { type Area } from 'react-easy-crop';
import 'react-easy-crop/react-easy-crop.css';

import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { useT } from '@/lib/i18n';

type ImageCropDialogProps = {
    open: boolean;
    imageSrc: string | null;
    onOpenChange: (open: boolean) => void;
    onCropped: (file: File) => void;
    /** Output file name stem; defaults to logo.png. */
    fileName?: string;
};

/** Square crop of an image before it is uploaded as a workspace logo. */
export function ImageCropDialog({
    open,
    imageSrc,
    onOpenChange,
    onCropped,
    fileName = 'logo.png',
}: ImageCropDialogProps) {
    const t = useT();
    const [crop, setCrop] = useState({ x: 0, y: 0 });
    const [zoom, setZoom] = useState(1);
    const [area, setArea] = useState<Area | null>(null);
    const [busy, setBusy] = useState(false);

    const onCropComplete = useCallback((_area: Area, pixels: Area) => {
        setArea(pixels);
    }, []);

    async function confirm() {
        if (!imageSrc || !area || busy) return;
        setBusy(true);
        try {
            const file = await cropToFile(imageSrc, area, fileName);
            onCropped(file);
            onOpenChange(false);
        } finally {
            setBusy(false);
        }
    }

    return (
        <Dialog
            open={open}
            onOpenChange={(next) => {
                if (!next) {
                    setCrop({ x: 0, y: 0 });
                    setZoom(1);
                    setArea(null);
                }
                onOpenChange(next);
            }}
        >
            <DialogContent className="sm:max-w-lg" aria-describedby={undefined}>
                <DialogTitle>{t('Crop logo')}</DialogTitle>
                <div className="relative h-72 overflow-hidden rounded-lg bg-zinc-900">
                    {imageSrc ? (
                        <Cropper
                            image={imageSrc}
                            crop={crop}
                            zoom={zoom}
                            aspect={1}
                            onCropChange={setCrop}
                            onZoomChange={setZoom}
                            onCropComplete={onCropComplete}
                        />
                    ) : null}
                </div>
                <label className="flex items-center gap-3 text-sm text-zinc-600 dark:text-zinc-300">
                    <span className="w-12 shrink-0">{t('Zoom')}</span>
                    <input
                        type="range"
                        min={1}
                        max={3}
                        step={0.05}
                        value={zoom}
                        onChange={(event) => setZoom(Number(event.target.value))}
                        className="w-full"
                    />
                </label>
                <div className="flex justify-end gap-2">
                    <Button type="button" variant="outline" disabled={busy} onClick={() => onOpenChange(false)}>
                        {t('Cancel')}
                    </Button>
                    <Button type="button" disabled={busy || !area} onClick={() => void confirm()}>
                        {busy ? t('Uploading...') : t('Use crop')}
                    </Button>
                </div>
            </DialogContent>
        </Dialog>
    );
}

async function cropToFile(src: string, area: Area, fileName: string): Promise<File> {
    const image = await loadImage(src);
    const canvas = document.createElement('canvas');
    const size = Math.max(1, Math.round(Math.min(area.width, area.height)));
    canvas.width = size;
    canvas.height = size;
    const ctx = canvas.getContext('2d');
    if (!ctx) {
        throw new Error('canvas');
    }
    ctx.drawImage(image, area.x, area.y, area.width, area.height, 0, 0, size, size);
    const blob = await new Promise<Blob>((resolve, reject) => {
        canvas.toBlob((next) => (next ? resolve(next) : reject(new Error('blob'))), 'image/png');
    });
    return new File([blob], fileName.replace(/\.\w+$/, '') + '.png', { type: 'image/png' });
}

function loadImage(src: string): Promise<HTMLImageElement> {
    return new Promise((resolve, reject) => {
        const image = new Image();
        image.addEventListener('load', () => resolve(image));
        image.addEventListener('error', () => reject(new Error('image')));
        image.crossOrigin = 'anonymous';
        image.src = src;
    });
}
