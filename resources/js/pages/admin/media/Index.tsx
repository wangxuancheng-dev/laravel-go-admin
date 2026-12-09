import { Link, router } from '@inertiajs/react';
import { createColumnHelper, type RowSelectionState } from '@tanstack/react-table';
import { FileIcon, FolderCog, Link2, Pencil, Upload } from 'lucide-react';
import { useMemo, useRef, useState, type ChangeEvent } from 'react';

import { BulkBar } from '@/components/bulk-bar';
import { useConfirm } from '@/components/confirm-dialog';
import { DataTable } from '@/components/data-table';
import { ImageLightbox, type LightboxImage } from '@/components/image-lightbox';
import { FilterField, filterSelectClass, ListFilters } from '@/components/list-filters';
import {
    MediaEditDialog,
    MediaFoldersDialog,
    MediaShareDialog,
    type EditableMedia,
    type MediaFolder,
} from '@/components/media-dialogs';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { RecordActions } from '@/components/record-actions';
import { TrashToggle } from '@/components/trash-toggle';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { Progress } from '@/components/ui/progress';
import { formatBytes, useFormatDateTime, useT } from '@/lib/i18n';
import { listEmptyMessage, useListQuery } from '@/lib/list-query';
import { mediaDimensions, uploadErrorMessage, uploadMediaFile } from '@/lib/media-upload';
import { toast } from '@/lib/toast';
import { useBase, useCan } from '@/lib/utils';
import { useVisitLock } from '@/lib/visit-lock';
import type { CursorPaginator } from '@/types';

type MediaUsage = {
    type: string;
    /** English label of the record kind, from the module's media usable registration. */
    kind: string;
    id: number;
    label: string;
    href: string;
};

type MediaFile = EditableMedia & {
    size: number;
    url: string;
    /** Small copy for previews; absent when the file has none. */
    thumb_url?: string;
    /** Screen-sized copy of a large image; absent when the file is small enough. */
    medium_url?: string;
    source?: string;
    /** Copies made from this file, such as watermarked ones; the file itself is unchanged. */
    variants?: { kind: string; url: string; created_at: string }[];
    usage_count?: number;
    usages?: MediaUsage[];
    created_at: string;
    user?: { id: number; name: string } | null;
};

const column = createColumnHelper<MediaFile>();

type SourceOption = { value: string; label: string };

const noSources: SourceOption[] = [];

const noFolders: MediaFolder[] = [];

type UploadMode = 'public' | 'private';

function sourceLabel(t: (key: string) => string, sources: SourceOption[], source?: string) {
    const match = sources.find((option) => option.value === source);
    return match ? t(match.label) : t('Media library');
}

function isImage(mime: string) {
    return mime.startsWith('image/');
}

function usageLabel(t: (key: string) => string, usage: MediaUsage) {
    return `${t(usage.kind)}: ${usage.label}`;
}

/** Compact used-by cell: count badge, one preview link, the rest in a popover. */
function UsedByCell({ usages, count }: { usages: MediaUsage[]; count: number }) {
    const t = useT();
    if (count < 1) {
        return <span className="text-sm text-zinc-400 dark:text-zinc-500">{t('Unused')}</span>;
    }
    const preview = usages[0];
    const rest = Math.max(count - 1, 0);

    return (
        <div className="flex min-w-0 flex-col gap-1 md:min-w-40">
            <Badge variant="outline" className="w-fit">
                {t('{count} uses', { count })}
            </Badge>
            {preview ? (
                preview.href ? (
                    <Link
                        href={preview.href}
                        className="truncate text-sm text-zinc-700 underline-offset-2 hover:underline dark:text-zinc-300"
                        title={usageLabel(t, preview)}
                    >
                        {usageLabel(t, preview)}
                    </Link>
                ) : (
                    <span className="truncate text-sm text-zinc-700 dark:text-zinc-300">{usageLabel(t, preview)}</span>
                )
            ) : null}
            {rest > 0 ? (
                <Popover>
                    <PopoverTrigger asChild>
                        <button
                            type="button"
                            className="w-fit text-left text-xs text-zinc-500 underline-offset-2 hover:underline dark:text-zinc-400"
                        >
                            {t('+{count} more', { count: rest })}
                        </button>
                    </PopoverTrigger>
                    <PopoverContent className="max-h-64 w-64 overflow-y-auto p-2" align="start">
                        <ul className="space-y-1">
                            {usages.map((usage) => (
                                <li key={`${usage.type}-${usage.id}`}>
                                    {usage.href ? (
                                        <Link
                                            href={usage.href}
                                            className="block truncate rounded px-2 py-1 text-sm text-zinc-700 hover:bg-zinc-100 dark:text-zinc-300 dark:hover:bg-zinc-800"
                                            title={usageLabel(t, usage)}
                                        >
                                            {usageLabel(t, usage)}
                                        </Link>
                                    ) : (
                                        <span className="block truncate px-2 py-1 text-sm text-zinc-700 dark:text-zinc-300">
                                            {usageLabel(t, usage)}
                                        </span>
                                    )}
                                </li>
                            ))}
                        </ul>
                        {usages.length < count ? (
                            <p className="border-t border-zinc-100 px-2 py-1.5 text-xs text-zinc-500 dark:border-zinc-800 dark:text-zinc-400">
                                {t('Showing {shown} of {total}', { shown: usages.length, total: count })}
                            </p>
                        ) : null}
                    </PopoverContent>
                </Popover>
            ) : null}
        </div>
    );
}

function FilePreview({ file, onOpen }: { file: MediaFile; onOpen?: () => void }) {
    if (isImage(file.mime)) {
        return (
            <button
                type="button"
                onClick={onOpen}
                className="shrink-0 cursor-zoom-in rounded-md focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-400 dark:ring-zinc-600"
                aria-label={file.name}
            >
                <img
                    src={file.thumb_url || file.url}
                    alt=""
                    className="h-12 w-12 rounded-md border border-zinc-200 dark:border-zinc-800 bg-zinc-50 dark:bg-zinc-900 object-cover"
                />
            </button>
        );
    }
    return (
        <div className="flex h-12 w-12 shrink-0 items-center justify-center rounded-md border border-zinc-200 dark:border-zinc-800 bg-zinc-50 dark:bg-zinc-900 text-zinc-400 dark:text-zinc-500">
            <FileIcon className="h-5 w-5" />
        </div>
    );
}

function StorageUsage({ used, limit, own }: { used: number; limit: number; own: boolean }) {
    const t = useT();
    if (limit <= 0) {
        return (
            <p className="text-sm text-zinc-500 dark:text-zinc-400">
                {t('Storage used: {used}', { used: formatBytes(used) })}
                {own ? ` · ${t('Own storage')}` : null}
            </p>
        );
    }
    const percent = Math.min(100, Math.round((used / limit) * 100));
    return (
        <div className="max-w-md space-y-1.5">
            <p className="text-sm text-zinc-500 dark:text-zinc-400">
                {t('Storage used: {used} of {limit}', { used: formatBytes(used), limit: formatBytes(limit) })}
            </p>
            <Progress value={percent} />
        </div>
    );
}

export default function MediaIndex({
    files,
    trash = false,
    trash_days: trashDays = 30,
    q = '',
    kind = '',
    source = '',
    used = '',
    sources = noSources,
    folders = noFolders,
    folder = '',
    storage,
    protected: protectedFiles = false,
}: {
    files: CursorPaginator<MediaFile>;
    trash?: boolean;
    trash_days?: number;
    q?: string;
    kind?: string;
    source?: string;
    used?: string;
    sources?: SourceOption[];
    folders?: MediaFolder[];
    /** A folder id, "none" for files in no folder, or "" for all. */
    folder?: string;
    /** Bytes the library takes up; limit 0 means the plan sets none. */
    storage?: { used: number; limit: number; own_storage: boolean };
    /** The plan allows private files. */
    protected?: boolean;
}) {
    const t = useT();
    const base = useBase();
    const can = useCan();
    const formatDateTime = useFormatDateTime();
    const inputRef = useRef<HTMLInputElement>(null);
    const [uploading, setUploading] = useState(false);
    const [uploadMode, setUploadMode] = useState<UploadMode>('public');
    const [progress, setProgress] = useState<number | null>(null);
    const [lightbox, setLightbox] = useState<LightboxImage | null>(null);
    const [editing, setEditing] = useState<MediaFile | null>(null);
    const [sharing, setSharing] = useState<MediaFile | null>(null);
    const [foldersOpen, setFoldersOpen] = useState(false);
    const [rowSelection, setRowSelection] = useState<RowSelectionState>({});
    const selectedIds = Object.keys(rowSelection)
        .filter((id) => rowSelection[id])
        .map(Number);
    const confirm = useConfirm();
    const { busy, run, confirmThen } = useVisitLock();
    const manage = can('media.manage');
    const list = useListQuery(
        `${base}/media`,
        { q, kind, source, used, folder },
        { fixed: { trash: trash ? '1' : undefined }, onVisit: () => setRowSelection({}) },
    );
    const uploadFolder = /^\d+$/.test(folder) ? Number(folder) : undefined;

    function openFile(file: MediaFile) {
        if (isImage(file.mime)) {
            setLightbox({ url: file.medium_url || file.url, name: file.name });
            return;
        }
        window.open(file.url, '_blank', 'noopener,noreferrer');
    }

    const bulkDone = { onSuccess: () => setRowSelection({}) };

    function bulkUpdate(data: { folder_id?: number | null; visibility?: string }) {
        run((opts) => router.post(`${base}/media/bulk-update`, { ids: selectedIds, ...data }, opts), bulkDone);
    }

    async function bulkTrash() {
        await confirmThen(
            () =>
                confirm({
                    title: t('Move {count} selected files to trash?', { count: selectedIds.length }),
                    description: t('Files in use are skipped.'),
                    confirmLabel: t('Move to trash'),
                    destructive: true,
                }),
            (opts) => router.post(`${base}/media/bulk-destroy`, { ids: selectedIds }, opts),
            bulkDone,
        );
    }

    async function bulkRestore() {
        await confirmThen(
            () =>
                confirm({
                    title: t('Restore {count} selected files?', { count: selectedIds.length }),
                    confirmLabel: t('Restore'),
                }),
            (opts) => router.post(`${base}/media/bulk-restore`, { ids: selectedIds }, opts),
            bulkDone,
        );
    }

    async function bulkForceDelete() {
        await confirmThen(
            () =>
                confirm({
                    title: t('Permanently delete {count} selected files?', { count: selectedIds.length }),
                    description: t("This can't be undone."),
                    confirmLabel: t('Delete forever'),
                    destructive: true,
                }),
            (opts) => router.post(`${base}/media/bulk-force-destroy`, { ids: selectedIds }, opts),
            bulkDone,
        );
    }

    const columns = useMemo(
        () => [
            column.display({
                id: 'file',
                header: t('File'),
                cell: ({ row }) => {
                    const file = row.original;
                    const stamped = file.variants?.findLast((variant) => variant.kind === 'watermark');
                    return (
                        <div className="flex min-w-0 items-center gap-3 py-1 md:min-w-56">
                            <FilePreview file={file} onOpen={() => openFile(file)} />
                            <div className="min-w-0 space-y-0.5">
                                <button
                                    type="button"
                                    className="block max-w-full truncate text-left font-medium text-zinc-900 dark:text-zinc-50 underline-offset-4 hover:underline"
                                    onClick={() => openFile(file)}
                                >
                                    {file.name}
                                </button>
                                <p className="truncate text-xs text-zinc-500 dark:text-zinc-400">
                                    {[file.mime, mediaDimensions(file)].filter(Boolean).join(' · ')}
                                </p>
                                {file.visibility === 'private' || stamped ? (
                                    <div className="flex gap-1">
                                        {file.visibility === 'private' ? (
                                            <Badge variant="outline">{t('Private')}</Badge>
                                        ) : null}
                                        {stamped ? (
                                            <button
                                                type="button"
                                                onClick={() =>
                                                    setLightbox({
                                                        url: stamped.url,
                                                        name: `${file.name} · ${t('Watermarked copy')}`,
                                                    })
                                                }
                                            >
                                                <Badge variant="outline">{t('Watermarked copy')}</Badge>
                                            </button>
                                        ) : null}
                                    </div>
                                ) : null}
                            </div>
                        </div>
                    );
                },
            }),
            column.accessor((row) => row.source ?? 'library', {
                id: 'source',
                header: t('Source'),
                cell: (info) => <Badge variant="secondary">{sourceLabel(t, sources, info.getValue())}</Badge>,
            }),
            column.display({
                id: 'used_by',
                header: t('Used by'),
                cell: ({ row }) => {
                    const usages = row.original.usages ?? [];
                    const count = row.original.usage_count ?? usages.length;
                    return <UsedByCell usages={usages} count={count} />;
                },
            }),
            column.accessor('size', {
                header: t('Size'),
                cell: (info) => <span className="whitespace-nowrap text-sm">{formatBytes(info.getValue())}</span>,
            }),
            column.accessor((row) => row.user?.name ?? '—', {
                id: 'owner',
                header: t('Owner'),
                cell: (info) => <span className="block max-w-28 truncate text-sm">{info.getValue()}</span>,
            }),
            column.accessor('created_at', {
                header: t('Created'),
                cell: (info) => (
                    <span className="whitespace-nowrap text-sm text-zinc-600 dark:text-zinc-400">
                        {formatDateTime(info.getValue())}
                    </span>
                ),
            }),
            ...(manage
                ? [
                      column.display({
                          id: 'actions',
                          header: t('Actions'),
                          cell: ({ row }) => (
                              <div className="flex items-center gap-1">
                                  {!trash ? (
                                      <Button
                                          size="sm"
                                          variant="ghost"
                                          aria-label={t('Edit')}
                                          title={t('Edit')}
                                          onClick={() => setEditing(row.original)}
                                      >
                                          <Pencil className="h-4 w-4" />
                                      </Button>
                                  ) : null}
                                  {!trash && row.original.visibility === 'private' ? (
                                      <Button
                                          size="sm"
                                          variant="ghost"
                                          aria-label={t('Share link')}
                                          title={t('Share link')}
                                          onClick={() => setSharing(row.original)}
                                      >
                                          <Link2 className="h-4 w-4" />
                                      </Button>
                                  ) : null}
                                  <RecordActions
                                      href={`${base}/media/${row.original.id}`}
                                      name={row.original.name}
                                      canEdit={false}
                                      canDelete={!row.original.in_use}
                                      canRestore={trash}
                                      deleteBlockedReason={
                                          row.original.in_use ? t('Remove references before deleting.') : undefined
                                      }
                                      trash={trash}
                                  />
                              </div>
                          ),
                      }),
                  ]
                : []),
        ],
        [base, formatDateTime, manage, sources, t, trash],
    );

    async function onFilesSelected(event: ChangeEvent<HTMLInputElement>) {
        const selected = event.target.files;
        if (!selected?.length) {
            return;
        }
        setUploading(true);
        setProgress(0);
        try {
            const list = Array.from(selected);
            let added = 0;
            for (let i = 0; i < list.length; i += 1) {
                const file = list[i];
                const uploaded = await uploadMediaFile(base, file, {
                    source: 'library',
                    visibility: uploadMode,
                    folderId: uploadFolder,
                    onProgress: (percent) => {
                        const baseProgress = (i / list.length) * 100;
                        setProgress(Math.round(baseProgress + percent / list.length));
                    },
                });
                added += uploaded.existing ? 0 : 1;
            }
            toast.success(added === 0 ? t('This file is already in the library.') : t('File uploaded.'));
            router.reload({ only: ['files', 'storage', 'folders'] });
        } catch (error) {
            toast.error(uploadErrorMessage(t, error));
            router.reload({ only: ['files', 'storage', 'folders'] });
        } finally {
            setUploading(false);
            setProgress(null);
            event.target.value = '';
        }
    }

    const uploadButton =
        manage && !trash ? (
            <>
                <input ref={inputRef} type="file" className="hidden" multiple onChange={onFilesSelected} />
                {protectedFiles ? (
                    <select
                        aria-label={t('Upload as')}
                        className={filterSelectClass}
                        value={uploadMode}
                        disabled={uploading}
                        onChange={(e) => setUploadMode(e.target.value as UploadMode)}
                    >
                        <option value="public">{t('Public')}</option>
                        <option value="private">{t('Private')}</option>
                    </select>
                ) : null}
                <Button type="button" disabled={uploading} onClick={() => inputRef.current?.click()}>
                    <Upload className="h-4 w-4" />
                    {uploading ? t('Uploading…') : t('Upload')}
                </Button>
            </>
        ) : null;

    return (
        <Page
            title={trash ? t('Media trash') : t('Media')}
            actions={
                <div className="flex flex-wrap items-center gap-2">
                    {manage && !trash ? (
                        <Button type="button" variant="outline" onClick={() => setFoldersOpen(true)}>
                            <FolderCog className="h-4 w-4" />
                            {t('Folders')}
                        </Button>
                    ) : null}
                    {manage ? <TrashToggle href={`${base}/media`} trash={trash} params={list.params} /> : null}
                    {uploadButton}
                </div>
            }
        >
            <div className="space-y-2">
                {typeof progress === 'number' ? <Progress value={progress} className="max-w-md" /> : null}
                {storage ? <StorageUsage used={storage.used} limit={storage.limit} own={storage.own_storage} /> : null}
                {trash ? (
                    <p className="text-sm text-zinc-500 dark:text-zinc-400">
                        {t('Files are deleted permanently {days} days after they are moved to trash.', {
                            days: String(trashDays),
                        })}
                    </p>
                ) : null}
                <ListFilters
                    list={list}
                    search="q"
                    searchPlaceholder={t('Name, alt text, article title, #id or file URL…')}
                    fields={{
                        kind: {
                            label: t('Type'),
                            display: (value) =>
                                value === 'image'
                                    ? t('Images')
                                    : value === 'image_no_alt'
                                      ? t('Images without alt text')
                                      : t('Other files'),
                        },
                        source: {
                            label: t('Source'),
                            display: (value) => sourceLabel(t, sources, value),
                        },
                        used: {
                            label: t('Usage status'),
                            display: (value) => (value === '1' ? t('In use') : t('Unused')),
                        },
                        folder: {
                            label: t('Folder'),
                            display: (value) =>
                                value === 'none'
                                    ? t('No folder')
                                    : (folders.find((f) => String(f.id) === value)?.name ?? value),
                        },
                    }}
                >
                    <FilterField id="folder" label={t('Folder')}>
                        <select
                            id="folder"
                            className={filterSelectClass}
                            value={list.values.folder}
                            onChange={(e) => list.set({ folder: e.target.value })}
                        >
                            <option value="">{t('All folders')}</option>
                            <option value="none">{t('No folder')}</option>
                            {folders.map((f) => (
                                <option key={f.id} value={String(f.id)}>
                                    {f.name}
                                </option>
                            ))}
                        </select>
                    </FilterField>
                    <FilterField id="kind" label={t('Type')}>
                        <select
                            id="kind"
                            className={filterSelectClass}
                            value={list.values.kind}
                            onChange={(e) => list.set({ kind: e.target.value })}
                        >
                            <option value="">{t('All types')}</option>
                            <option value="image">{t('Images')}</option>
                            <option value="image_no_alt">{t('Images without alt text')}</option>
                            <option value="other">{t('Other files')}</option>
                        </select>
                    </FilterField>
                    <FilterField id="source" label={t('Source')}>
                        <select
                            id="source"
                            className={filterSelectClass}
                            value={list.values.source}
                            onChange={(e) => list.set({ source: e.target.value })}
                        >
                            <option value="">{t('All sources')}</option>
                            <option value="library">{t('Media library')}</option>
                            {sources.map((option) => (
                                <option key={option.value} value={option.value}>
                                    {t(option.label)}
                                </option>
                            ))}
                        </select>
                    </FilterField>
                    <FilterField id="used" label={t('Usage status')}>
                        <select
                            id="used"
                            className={filterSelectClass}
                            value={list.values.used}
                            onChange={(e) => list.set({ used: e.target.value })}
                        >
                            <option value="">{t('All files')}</option>
                            <option value="1">{t('In use')}</option>
                            <option value="0">{t('Unused')}</option>
                        </select>
                    </FilterField>
                </ListFilters>

                <DataTable
                    columns={columns}
                    data={files.data}
                    getRowId={(row) => String(row.id)}
                    enableRowSelection={manage ? true : undefined}
                    rowSelection={manage ? rowSelection : undefined}
                    onRowSelectionChange={manage ? setRowSelection : undefined}
                    onRefresh={list.refresh}
                    loading={list.pending}
                    empty={listEmptyMessage(t, list, { trash, empty: t('No media.') })}
                    emptyAction={
                        list.active.length === 0 && !trash && manage ? (
                            <Button
                                type="button"
                                size="sm"
                                disabled={uploading}
                                onClick={() => inputRef.current?.click()}
                            >
                                <Upload className="h-4 w-4" />
                                {t('Upload')}
                            </Button>
                        ) : undefined
                    }
                    toolbarStart={
                        manage ? (
                            <BulkBar inline count={selectedIds.length} onClear={() => setRowSelection({})}>
                                {trash ? (
                                    <>
                                        <Button size="sm" variant="outline" disabled={busy} onClick={bulkRestore}>
                                            {t('Restore')}
                                        </Button>
                                        <Button
                                            size="sm"
                                            variant="destructive"
                                            disabled={busy}
                                            onClick={bulkForceDelete}
                                        >
                                            {t('Delete forever')}
                                        </Button>
                                    </>
                                ) : (
                                    <>
                                        <select
                                            aria-label={t('Move to folder')}
                                            className={filterSelectClass}
                                            value=""
                                            disabled={busy}
                                            onChange={(e) =>
                                                bulkUpdate({
                                                    folder_id:
                                                        e.target.value === 'none' ? null : Number(e.target.value),
                                                })
                                            }
                                        >
                                            <option value="" disabled>
                                                {t('Move to folder…')}
                                            </option>
                                            <option value="none">{t('No folder')}</option>
                                            {folders.map((f) => (
                                                <option key={f.id} value={String(f.id)}>
                                                    {f.name}
                                                </option>
                                            ))}
                                        </select>
                                        <Button
                                            size="sm"
                                            variant="outline"
                                            disabled={busy}
                                            onClick={() => bulkUpdate({ visibility: 'public' })}
                                        >
                                            {t('Make public')}
                                        </Button>
                                        {protectedFiles ? (
                                            <Button
                                                size="sm"
                                                variant="outline"
                                                disabled={busy}
                                                onClick={() => bulkUpdate({ visibility: 'private' })}
                                            >
                                                {t('Make private')}
                                            </Button>
                                        ) : null}
                                        <Button size="sm" variant="destructive" disabled={busy} onClick={bulkTrash}>
                                            {t('Move to trash')}
                                        </Button>
                                    </>
                                )}
                            </BulkBar>
                        ) : undefined
                    }
                />
                <Pagination paginator={files} />
                <ImageLightbox image={lightbox} onClose={() => setLightbox(null)} />
                <MediaEditDialog
                    base={base}
                    file={editing}
                    folders={folders}
                    protectedFiles={protectedFiles}
                    onClose={() => setEditing(null)}
                />
                <MediaShareDialog base={base} file={sharing} onClose={() => setSharing(null)} />
                <MediaFoldersDialog base={base} folders={folders} open={foldersOpen} onOpenChange={setFoldersOpen} />
            </div>
        </Page>
    );
}
