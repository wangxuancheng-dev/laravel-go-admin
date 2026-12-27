import { Download, X } from 'lucide-react';

import { Dialog, DialogClose, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';

export type LightboxImage = {
    url: string;
    name?: string;
};

/** Full-viewport image preview opened from thumbnails or Markdown images. */
export function ImageLightbox({
    image,
    downloadable = false,
    onClose,
}: {
    image: LightboxImage | null;
    /** Offers to save the image; only for one this site serves, as browsers open others instead. */
    downloadable?: boolean;
    onClose: () => void;
}) {
    const t = useT();
    const open = Boolean(image);

    return (
        <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
            <DialogContent
                className={cn(
                    'max-h-[min(92vh,56rem)] w-[min(96vw,72rem)] max-w-none overflow-hidden border-zinc-800 bg-zinc-950 p-0 text-zinc-50 shadow-2xl',
                )}
                aria-describedby={undefined}
            >
                <div className="flex items-center justify-between gap-3 border-b border-zinc-800 px-4 py-3">
                    <DialogTitle className="truncate text-sm font-medium text-zinc-100">
                        {image?.name || t('Preview')}
                    </DialogTitle>
                    {image && downloadable ? (
                        <a
                            href={image.url}
                            download={image.name ?? ''}
                            className="ml-auto rounded-md p-1.5 text-zinc-400 hover:bg-zinc-800 hover:text-zinc-100"
                            aria-label={t('Download')}
                            title={t('Download')}
                        >
                            <Download className="h-4 w-4" />
                        </a>
                    ) : null}
                    <DialogClose asChild>
                        <button
                            type="button"
                            className="rounded-md p-1.5 text-zinc-400 dark:text-zinc-500 hover:bg-zinc-800 hover:text-zinc-100"
                            aria-label={t('Close')}
                        >
                            <X className="h-4 w-4" />
                        </button>
                    </DialogClose>
                </div>
                <div className="flex max-h-[calc(min(92vh,56rem)-3.25rem)] items-center justify-center overflow-auto bg-zinc-950 p-4">
                    {image ? (
                        <img
                            src={image.url}
                            alt={image.name || ''}
                            className="max-h-[calc(min(92vh,56rem)-5rem)] max-w-full object-contain"
                        />
                    ) : null}
                </div>
            </DialogContent>
        </Dialog>
    );
}
