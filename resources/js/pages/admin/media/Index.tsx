import { router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useRef, useState, type ChangeEvent, type FormEvent } from 'react';

import { DataTable } from '@/components/data-table';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { RecordActions } from '@/components/record-actions';
import { TrashToggle } from '@/components/trash-toggle';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { formatBytes, useFormatDateTime, useT } from '@/lib/i18n';
import { useBase, useCan } from '@/lib/utils';
import type { Paginator } from '@/types';

type MediaFile = {
    id: number;
    name: string;
    mime: string;
    size: number;
    url: string;
    created_at: string;
    user?: { id: number; name: string } | null;
};

const CHUNK_BYTES = 512 * 1024;
const CHUNK_THRESHOLD = 1024 * 1024;

const column = createColumnHelper<MediaFile>();

export default function MediaIndex({
    files,
    trash = false,
    q = '',
    kind = '',
}: {
    files: Paginator<MediaFile>;
    trash?: boolean;
    q?: string;
    kind?: string;
}) {
    const t = useT();
    const base = useBase();
    const can = useCan();
    const formatDateTime = useFormatDateTime();
    const inputRef = useRef<HTMLInputElement>(null);
    const [uploading, setUploading] = useState(false);
    const [search, setSearch] = useState(q);
    const [type, setType] = useState(kind);
    const manage = can('media.manage');
    const filtered = Boolean(q || kind);
    const filterParams = useMemo(
        () => ({
            q: search.trim() || undefined,
            kind: type || undefined,
        }),
        [search, type],
    );

    const columns = useMemo(
        () => [
            column.accessor('id', { header: 'ID' }),
            column.accessor('name', {
                header: t('Name'),
                cell: (info) => (
                    <a
                        className="text-primary hover:underline"
                        href={info.row.original.url}
                        target="_blank"
                        rel="noreferrer"
                    >
                        {info.getValue()}
                    </a>
                ),
            }),
            column.accessor('mime', { header: t('Type') }),
            column.accessor('size', {
                header: t('Size'),
                cell: (info) => formatBytes(info.getValue()),
            }),
            column.accessor((row) => row.user?.name ?? '-', { id: 'owner', header: t('Owner') }),
            column.accessor('created_at', {
                header: t('Created'),
                cell: (info) => formatDateTime(info.getValue()),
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
                                  canDelete
                                  trash={trash}
                              />
                          ),
                      }),
                  ]
                : []),
        ],
        [base, formatDateTime, manage, t, trash],
    );

    async function uploadChunks(file: File) {
        const uploadId = crypto.randomUUID();
        const total = Math.ceil(file.size / CHUNK_BYTES);
        for (let index = 0; index < total; index += 1) {
            const formData = new FormData();
            formData.append('upload_id', uploadId);
            formData.append('index', String(index));
            formData.append('total', String(total));
            formData.append('name', file.name);
            formData.append('chunk', file.slice(index * CHUNK_BYTES, (index + 1) * CHUNK_BYTES), file.name);
            const res = await fetch(`${base}/media/chunks`, {
                method: 'POST',
                body: formData,
                credentials: 'same-origin',
                headers: { Accept: 'application/json', 'X-Requested-With': 'XMLHttpRequest' },
            });
            if (!res.ok) {
                throw new Error('chunk upload failed');
            }
            const body = (await res.json()) as { complete?: boolean };
            if (body.complete) {
                router.reload({ only: ['files'] });
                return;
            }
        }
    }

    async function onFilesSelected(event: ChangeEvent<HTMLInputElement>) {
        const selected = event.target.files;
        if (!selected?.length) {
            return;
        }
        setUploading(true);
        try {
            for (const file of selected) {
                if (file.size > CHUNK_THRESHOLD) {
                    await uploadChunks(file);
                } else {
                    const formData = new FormData();
                    formData.append('file', file);
                    await new Promise<void>((resolve, reject) => {
                        router.post(`${base}/media`, formData, {
                            forceFormData: true,
                            preserveScroll: true,
                            onSuccess: () => resolve(),
                            onError: () => reject(new Error('upload failed')),
                        });
                    });
                }
            }
        } finally {
            setUploading(false);
            event.target.value = '';
        }
    }

    function applyFilter(event: FormEvent) {
        event.preventDefault();
        router.get(
            `${base}/media`,
            { ...filterParams, trash: trash || undefined },
            { preserveState: true },
        );
    }

    function clearFilter() {
        setSearch('');
        setType('');
        router.get(`${base}/media`, { trash: trash || undefined }, { preserveState: true });
    }

    return (
        <Page
            title={trash ? t('Media trash') : t('Media')}
            actions={manage ? <TrashToggle href={`${base}/media`} trash={trash} params={filterParams} /> : undefined}
        >
            <div className="space-y-4">
                {manage && !trash && (
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Upload')}</CardTitle>
                            <CardDescription>{t('Files larger than 1 MB upload in 512 KB chunks.')}</CardDescription>
                        </CardHeader>
                        <CardContent className="flex flex-wrap items-center gap-3">
                            <input ref={inputRef} type="file" className="hidden" multiple onChange={onFilesSelected} />
                            <Button type="button" disabled={uploading} onClick={() => inputRef.current?.click()}>
                                {uploading ? t('Uploading…') : t('Choose files')}
                            </Button>
                        </CardContent>
                    </Card>
                )}
                <form className="flex flex-wrap items-end gap-3" onSubmit={applyFilter}>
                    <div className="space-y-1">
                        <Label htmlFor="q">{t('Search')}</Label>
                        <Input
                            id="q"
                            type="search"
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                            placeholder={t('File name')}
                            className="w-56"
                        />
                    </div>
                    <div className="space-y-1">
                        <Label htmlFor="kind">{t('Type')}</Label>
                        <select
                            id="kind"
                            className="flex h-9 min-w-36 rounded-md border border-zinc-200 bg-white px-3 text-sm"
                            value={type}
                            onChange={(e) => setType(e.target.value)}
                        >
                            <option value="">{t('All types')}</option>
                            <option value="image">{t('Images')}</option>
                            <option value="other">{t('Other files')}</option>
                        </select>
                    </div>
                    <Button type="submit" size="sm">
                        {t('Filter')}
                    </Button>
                    <Button type="button" size="sm" variant="outline" onClick={clearFilter}>
                        {t('Clear')}
                    </Button>
                </form>
                <DataTable
                    columns={columns}
                    data={files.data}
                    empty={
                        filtered ? t('No results match your filters.') : trash ? t('Trash is empty.') : t('No media.')
                    }
                />
                <Pagination paginator={files} />
            </div>
        </Page>
    );
}
