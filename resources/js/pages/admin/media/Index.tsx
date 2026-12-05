import { Link, router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { FileIcon, Upload } from 'lucide-react';
import { useMemo, useRef, useState, type ChangeEvent } from 'react';

import { DataTable } from '@/components/data-table';
import { ImageLightbox, type LightboxImage } from '@/components/image-lightbox';
import { FilterField, filterSelectClass, ListFilters } from '@/components/list-filters';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { RecordActions } from '@/components/record-actions';
import { TrashToggle } from '@/components/trash-toggle';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Progress } from '@/components/ui/progress';
import { formatBytes, useFormatDateTime, useT } from '@/lib/i18n';
import { listEmptyMessage, useListQuery } from '@/lib/list-query';
import { uploadMediaFile } from '@/lib/media-upload';
import { toast } from '@/lib/toast';
import { useBase, useCan } from '@/lib/utils';
import type { Paginator } from '@/types';

type MediaUsage = {
    type: string;
    id: number;
    label: string;
    href: string;
};

type MediaFile = {
    id: number;
    name: string;
    mime: string;
    size: number;
    url: string;
    source?: string;
    in_use?: boolean;
    usages?: MediaUsage[];
    created_at: string;
    user?: { id: number; name: string } | null;
};

const column = createColumnHelper<MediaFile>();

function sourceLabel(t: (key: string) => string, source?: string) {
    switch (source) {
        case 'article':
            return t('Article editor');
        default:
            return t('Media library');
    }
}

function isImage(mime: string) {
    return mime.startsWith('image/');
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
                    src={file.url}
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

export default function MediaIndex({
    files,
    trash = false,
    q = '',
    kind = '',
    source = '',
    used = '',
    sort = 'id',
    dir = 'desc',
}: {
    files: Paginator<MediaFile>;
    trash?: boolean;
    q?: string;
    kind?: string;
    source?: string;
    used?: string;
    sort?: string;
    dir?: string;
}) {
    const t = useT();
    const base = useBase();
    const can = useCan();
    const formatDateTime = useFormatDateTime();
    const inputRef = useRef<HTMLInputElement>(null);
    const [uploading, setUploading] = useState(false);
    const [progress, setProgress] = useState<number | null>(null);
    const [lightbox, setLightbox] = useState<LightboxImage | null>(null);
    const manage = can('media.manage');
    const list = useListQuery(
        `${base}/media`,
        { q, kind, source, used, sort, dir },
        {
            sortable: ['id', 'name', 'size', 'created_at'],
            fixed: { trash: trash ? '1' : undefined },
        },
    );

    function openFile(file: MediaFile) {
        if (isImage(file.mime)) {
            setLightbox({ url: file.url, name: file.name });
            return;
        }
        window.open(file.url, '_blank', 'noopener,noreferrer');
    }

    const columns = useMemo(
        () => [
            column.display({
                id: 'file',
                header: t('File'),
                cell: ({ row }) => {
                    const file = row.original;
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
                                <p className="truncate text-xs text-zinc-500 dark:text-zinc-400">{file.mime}</p>
                            </div>
                        </div>
                    );
                },
            }),
            column.accessor((row) => row.source ?? 'library', {
                id: 'source',
                header: t('Source'),
                cell: (info) => <Badge variant="secondary">{sourceLabel(t, info.getValue())}</Badge>,
            }),
            column.display({
                id: 'used_by',
                header: t('Used by'),
                cell: ({ row }) => {
                    const usages = row.original.usages ?? [];
                    if (!usages.length) {
                        return <span className="text-sm text-zinc-400 dark:text-zinc-500">{t('Unused')}</span>;
                    }
                    return (
                        <div className="flex min-w-0 flex-col gap-1.5 md:min-w-44">
                            <Badge variant="outline" className="w-fit">
                                {t('In use')}
                            </Badge>
                            {usages.map((usage) =>
                                usage.href ? (
                                    <Link
                                        key={`${usage.type}-${usage.id}`}
                                        href={usage.href}
                                        className="truncate text-sm text-zinc-700 dark:text-zinc-300 underline-offset-2 hover:underline"
                                        title={usage.label}
                                    >
                                        {usage.type === 'article' ? t('Article') : usage.type}: {usage.label}
                                    </Link>
                                ) : (
                                    <span
                                        key={`${usage.type}-${usage.id}`}
                                        className="truncate text-sm text-zinc-700 dark:text-zinc-300"
                                    >
                                        {usage.label}
                                    </span>
                                ),
                            )}
                        </div>
                    );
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
                          ),
                      }),
                  ]
                : []),
        ],
        [base, formatDateTime, manage, t, trash],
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
            for (let i = 0; i < list.length; i += 1) {
                const file = list[i];
                await uploadMediaFile(base, file, {
                    source: 'library',
                    onProgress: (percent) => {
                        const baseProgress = (i / list.length) * 100;
                        setProgress(Math.round(baseProgress + percent / list.length));
                    },
                });
            }
            toast.success(t('File uploaded.'));
            router.reload({ only: ['files'] });
        } catch {
            toast.error(t('Upload failed.'));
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
                    {manage ? <TrashToggle href={`${base}/media`} trash={trash} params={list.params} /> : null}
                    {uploadButton}
                </div>
            }
        >
            <div className="space-y-5">
                {typeof progress === 'number' ? <Progress value={progress} className="max-w-md" /> : null}
                <ListFilters
                    list={list}
                    search="q"
                    searchPlaceholder={t('File name')}
                    fields={{
                        kind: {
                            label: t('Type'),
                            display: (value) => (value === 'image' ? t('Images') : t('Other files')),
                        },
                        source: {
                            label: t('Source'),
                            display: (value) => sourceLabel(t, value),
                        },
                        used: {
                            label: t('Usage status'),
                            display: (value) => (value === '1' ? t('In use') : t('Unused')),
                        },
                    }}
                >
                    <FilterField id="kind" label={t('Type')}>
                        <select
                            id="kind"
                            className={filterSelectClass}
                            value={list.values.kind}
                            onChange={(e) => list.set({ kind: e.target.value })}
                        >
                            <option value="">{t('All types')}</option>
                            <option value="image">{t('Images')}</option>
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
                            <option value="article">{t('Article editor')}</option>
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
                    loading={list.pending}
                    {...list.tableSort}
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
                />
                <Pagination paginator={files} />
                <ImageLightbox image={lightbox} onClose={() => setLightbox(null)} />
            </div>
        </Page>
    );
}
