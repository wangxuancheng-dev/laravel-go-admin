import { ExternalLink, X } from 'lucide-react';
import { useEffect, useState } from 'react';

import { Dialog, DialogClose, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { formatBytes, useT } from '@/lib/i18n';

export type PreviewFile = { name: string; mime: string; size: number; url: string };

/** Text past this many bytes is cut off; the whole file opens in a new tab. */
const textLimit = 512 * 1024;

/** The console shows these types in place; the server serves them from the app's origin. */
export function previewable(mime: string) {
    return mime === 'application/pdf' || isText(mime);
}

function isText(mime: string) {
    return mime === 'text/plain' || mime === 'text/csv' || mime === 'application/json';
}

type TextState = { status: 'loading' } | { status: 'failed' } | { status: 'ready'; text: string };

function useFileText(file: PreviewFile | null) {
    const [state, setState] = useState<TextState>({ status: 'loading' });
    const url = file && isText(file.mime) ? file.url : null;
    const json = file?.mime === 'application/json' && file.size <= textLimit;

    useEffect(() => {
        if (!url) return;
        const controller = new AbortController();
        setState({ status: 'loading' });
        fetch(url, { headers: { Range: `bytes=0-${textLimit - 1}` }, signal: controller.signal })
            .then((res) => {
                if (!res.ok) throw new Error(String(res.status));
                return res.arrayBuffer();
            })
            .then((buffer) => {
                const text = new TextDecoder().decode(buffer.slice(0, textLimit));
                setState({ status: 'ready', text: json ? prettyJSON(text) : text });
            })
            .catch(() => {
                if (!controller.signal.aborted) setState({ status: 'failed' });
            });
        return () => controller.abort();
    }, [url, json]);

    return state;
}

function prettyJSON(text: string) {
    try {
        return JSON.stringify(JSON.parse(text), null, 2);
    } catch {
        return text;
    }
}

export function PreviewDialog({ file, onClose }: { file: PreviewFile | null; onClose: () => void }) {
    const t = useT();
    const text = useFileText(file);

    return (
        <Dialog open={Boolean(file)} onOpenChange={(next) => !next && onClose()}>
            <DialogContent
                className="flex h-[min(92vh,56rem)] w-[min(96vw,72rem)] max-w-none flex-col gap-0 overflow-hidden p-0"
                aria-describedby={undefined}
            >
                <div className="flex items-center justify-between gap-3 border-b border-zinc-200 px-4 py-3 dark:border-zinc-800">
                    <DialogTitle className="truncate text-sm font-medium">{file?.name || t('Preview')}</DialogTitle>
                    <div className="flex shrink-0 items-center gap-1">
                        {file ? (
                            <a
                                href={file.url}
                                target="_blank"
                                rel="noopener noreferrer"
                                className="rounded-md p-1.5 text-zinc-500 hover:bg-zinc-100 hover:text-zinc-900 dark:text-zinc-400 dark:hover:bg-zinc-800 dark:hover:text-zinc-100"
                                aria-label={t('Open in new tab')}
                                title={t('Open in new tab')}
                            >
                                <ExternalLink className="h-4 w-4" />
                            </a>
                        ) : null}
                        <DialogClose asChild>
                            <button
                                type="button"
                                className="rounded-md p-1.5 text-zinc-500 hover:bg-zinc-100 hover:text-zinc-900 dark:text-zinc-400 dark:hover:bg-zinc-800 dark:hover:text-zinc-100"
                                aria-label={t('Close')}
                            >
                                <X className="h-4 w-4" />
                            </button>
                        </DialogClose>
                    </div>
                </div>
                {file?.mime === 'application/pdf' ? (
                    <iframe src={file.url} title={file.name} className="min-h-0 flex-1 bg-zinc-100 dark:bg-zinc-900" />
                ) : file ? (
                    <TextBody file={file} state={text} />
                ) : null}
            </DialogContent>
        </Dialog>
    );
}

function TextBody({ file, state }: { file: PreviewFile; state: TextState }) {
    const t = useT();
    if (state.status !== 'ready') {
        return (
            <p className="p-4 text-sm text-zinc-500 dark:text-zinc-400">
                {state.status === 'loading' ? t('Loading...') : t('Could not load the file.')}
            </p>
        );
    }
    return (
        <div className="min-h-0 flex-1 overflow-auto">
            {file.size > textLimit ? (
                <p className="border-b border-zinc-200 px-4 py-2 text-xs text-zinc-500 dark:border-zinc-800 dark:text-zinc-400">
                    {t('Showing the first {size}.', { size: formatBytes(textLimit) })}
                </p>
            ) : null}
            <pre className="whitespace-pre-wrap break-words p-4 font-mono text-xs text-zinc-800 dark:text-zinc-200">
                {state.text}
            </pre>
        </div>
    );
}
