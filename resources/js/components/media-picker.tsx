import { useEffect, useRef, useState } from 'react';

import { filterSelectClass } from '@/components/list-filters';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { formatBytes, useFormatDateTime, useT } from '@/lib/i18n';
import { FILTER_DEBOUNCE_MS } from '@/lib/list-query';
import {
    listMediaFiles,
    listMediaFolders,
    mediaDimensions,
    type MediaFolderOption,
    type UploadedMedia,
} from '@/lib/media-upload';
import { cn, useBase } from '@/lib/utils';

type MediaPickerProps = {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    onSelect: (file: UploadedMedia) => void;
    /** Media the body being edited already refers to, for the "in this text" filter. */
    bodyIds?: number[];
};

type Show = '' | 'mine' | 'body' | 'unused' | 'no_alt';

/** Modal grid for inserting an existing media-library image into Markdown. */
export function MediaPicker({ open, onOpenChange, onSelect, bodyIds = [] }: MediaPickerProps) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const [show, setShow] = useState<Show>('');
    const base = useBase();
    const [q, setQ] = useState('');
    const [folder, setFolder] = useState('');
    const [folders, setFolders] = useState<MediaFolderOption[]>([]);
    const [debouncedQ, setDebouncedQ] = useState('');
    const [cursor, setCursor] = useState<string | undefined>();
    const [nextCursor, setNextCursor] = useState<string | null>(null);
    const [prevCursor, setPrevCursor] = useState<string | null>(null);
    const [files, setFiles] = useState<UploadedMedia[]>([]);
    const [loading, setLoading] = useState(false);
    const [failed, setFailed] = useState(false);
    const requestId = useRef(0);

    useEffect(() => {
        if (!open) return;
        const timer = window.setTimeout(() => {
            setDebouncedQ((prev) => {
                if (prev !== q) setCursor(undefined);
                return q;
            });
        }, FILTER_DEBOUNCE_MS);
        return () => window.clearTimeout(timer);
    }, [q, open]);

    useEffect(() => {
        if (!open) return;
        void listMediaFolders(base)
            .then(setFolders)
            .catch(() => setFolders([]));
    }, [open, base]);

    useEffect(() => {
        if (!open) return;
        const id = ++requestId.current;
        setLoading(true);
        setFailed(false);
        void listMediaFiles(base, {
            q: debouncedQ,
            kind: show === 'no_alt' ? 'image_no_alt' : 'image',
            folder,
            mine: show === 'mine',
            unused: show === 'unused',
            ids: show === 'body' ? bodyIds : undefined,
            cursor,
        })
            .then((result) => {
                if (id !== requestId.current) return;
                setFiles(result.data);
                setNextCursor(result.next_cursor);
                setPrevCursor(result.prev_cursor);
            })
            .catch(() => {
                if (id !== requestId.current) return;
                setFiles([]);
                setNextCursor(null);
                setPrevCursor(null);
                setFailed(true);
            })
            .finally(() => {
                if (id === requestId.current) setLoading(false);
            });
        // bodyIds only matter while showing the body's files; the body can't change with the picker open.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [open, base, debouncedQ, folder, show, cursor]);

    useEffect(() => {
        if (!open) {
            setQ('');
            setDebouncedQ('');
            setFolder('');
            setShow('');
            setCursor(undefined);
            setNextCursor(null);
            setPrevCursor(null);
            setFiles([]);
            setFailed(false);
        }
    }, [open]);

    function choose(file: UploadedMedia) {
        onSelect(file);
        onOpenChange(false);
    }

    const hasPages = Boolean(nextCursor || prevCursor);

    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent
                className="flex max-h-[min(36rem,90vh)] flex-col gap-4 sm:max-w-2xl"
                aria-describedby={undefined}
            >
                <DialogTitle>{t('From library')}</DialogTitle>
                <div className="flex gap-2">
                    <Input
                        value={q}
                        onChange={(event) => setQ(event.target.value)}
                        placeholder={t('Name, alt text, article title or #id…')}
                        autoFocus
                        aria-label={t('Search')}
                    />
                    <select
                        aria-label={t('Show')}
                        className={filterSelectClass}
                        value={show}
                        onChange={(event) => {
                            setShow(event.target.value as Show);
                            setCursor(undefined);
                        }}
                    >
                        <option value="">{t('All images')}</option>
                        <option value="mine">{t('Uploaded by me')}</option>
                        {bodyIds.length > 0 ? <option value="body">{t('In this text')}</option> : null}
                        <option value="unused">{t('Unused')}</option>
                        <option value="no_alt">{t('Images without alt text')}</option>
                    </select>
                    {folders.length > 0 ? (
                        <select
                            aria-label={t('Folder')}
                            className={filterSelectClass}
                            value={folder}
                            onChange={(event) => {
                                setFolder(event.target.value);
                                setCursor(undefined);
                            }}
                        >
                            <option value="">{t('All folders')}</option>
                            <option value="none">{t('No folder')}</option>
                            {folders.map((f) => (
                                <option key={f.id} value={String(f.id)}>
                                    {f.name}
                                </option>
                            ))}
                        </select>
                    ) : null}
                </div>
                <div className="min-h-48 flex-1 overflow-y-auto">
                    {loading ? (
                        <p className="py-10 text-center text-sm text-zinc-500 dark:text-zinc-400">{t('Loading...')}</p>
                    ) : failed ? (
                        <p className="py-10 text-center text-sm text-zinc-500 dark:text-zinc-400">
                            {t('Could not load media.')}
                        </p>
                    ) : files.length === 0 ? (
                        <p className="py-10 text-center text-sm text-zinc-500 dark:text-zinc-400">{t('No results.')}</p>
                    ) : (
                        <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3">
                            {files.map((file) => (
                                <li key={file.id}>
                                    <button
                                        type="button"
                                        onClick={() => choose(file)}
                                        className={cn(
                                            'group flex w-full flex-col overflow-hidden rounded-lg border border-zinc-200 bg-zinc-50 text-left transition-colors',
                                            'hover:border-zinc-400 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-400',
                                            'dark:border-zinc-800 dark:bg-zinc-950 dark:hover:border-zinc-600 dark:focus-visible:ring-zinc-600',
                                        )}
                                    >
                                        <img
                                            src={file.thumb_url || file.url}
                                            alt=""
                                            className="aspect-square w-full bg-zinc-100 object-cover dark:bg-zinc-900"
                                        />
                                        <span className="min-w-0 space-y-0.5 px-2 py-1.5" title={file.name}>
                                            <span className="block truncate text-xs text-zinc-700 group-hover:text-zinc-900 dark:text-zinc-300 dark:group-hover:text-zinc-50">
                                                {file.alt || file.name}
                                            </span>
                                            {file.alt ? (
                                                <span className="block truncate text-[11px] text-zinc-500 dark:text-zinc-400">
                                                    {file.name}
                                                </span>
                                            ) : null}
                                            <span className="block truncate text-[11px] text-zinc-500 dark:text-zinc-400">
                                                {[
                                                    mediaDimensions(file),
                                                    formatBytes(file.size),
                                                    folders.find((f) => f.id === file.folder_id)?.name,
                                                ]
                                                    .filter(Boolean)
                                                    .join(' · ')}
                                            </span>
                                            <span className="block truncate text-[11px] text-zinc-500 dark:text-zinc-400">
                                                {[
                                                    file.created_at ? formatDateTime(file.created_at) : '',
                                                    file.user?.name,
                                                ]
                                                    .filter(Boolean)
                                                    .join(' · ')}
                                            </span>
                                        </span>
                                    </button>
                                </li>
                            ))}
                        </ul>
                    )}
                </div>
                {hasPages ? (
                    <div className="flex items-center justify-end gap-2">
                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            disabled={!prevCursor || loading}
                            onClick={() => prevCursor && setCursor(prevCursor)}
                        >
                            {t('Previous')}
                        </Button>
                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            disabled={!nextCursor || loading}
                            onClick={() => nextCursor && setCursor(nextCursor)}
                        >
                            {t('Next')}
                        </Button>
                    </div>
                ) : null}
            </DialogContent>
        </Dialog>
    );
}
