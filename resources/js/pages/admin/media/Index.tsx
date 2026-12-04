import { router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useRef, useState, type ChangeEvent } from 'react';

import { DataTable } from '@/components/data-table';
import { FilterField, filterSelectClass, ListFilters } from '@/components/list-filters';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { RecordActions } from '@/components/record-actions';
import { TrashToggle } from '@/components/trash-toggle';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { formatBytes, useFormatDateTime, useT } from '@/lib/i18n';
import { useListQuery } from '@/lib/list-query';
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
    sort = 'id',
    dir = 'desc',
}: {
    files: Paginator<MediaFile>;
    trash?: boolean;
    q?: string;
    kind?: string;
    sort?: string;
    dir?: string;
}) {
    const t = useT();
    const base = useBase();
    const can = useCan();
    const formatDateTime = useFormatDateTime();
    const inputRef = useRef<HTMLInputElement>(null);
    const [uploading, setUploading] = useState(false);
    const manage = can('media.manage');
    const list = useListQuery(
        `${base}/media`,
        { q, kind, sort, dir },
        { sortable: ['id', 'name', 'size', 'created_at'], fixed: { trash: trash ? '1' : undefined } },
    );

    const columns = useMemo(
        () => [
            column.accessor('id', { header: t('ID') }),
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

    return (
        <Page
            title={trash ? t('Media trash') : t('Media')}
            actions={manage ? <TrashToggle href={`${base}/media`} trash={trash} params={list.params} /> : undefined}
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
                <ListFilters
                    list={list}
                    search="q"
                    searchPlaceholder={t('File name')}
                    fields={{
                        kind: {
                            label: t('Type'),
                            display: (value) => (value === 'image' ? t('Images') : t('Other files')),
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
                </ListFilters>
                <DataTable
                    columns={columns}
                    data={files.data}
                    {...list.tableSort}
                    empty={
                        list.active.length > 0
                            ? t('No results match your filters.')
                            : trash
                              ? t('Trash is empty.')
                              : t('No media.')
                    }
                />
                <Pagination paginator={files} />
            </div>
        </Page>
    );
}
