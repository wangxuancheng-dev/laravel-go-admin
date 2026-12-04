import { Link, router } from '@inertiajs/react';
import { createColumnHelper } from '@tanstack/react-table';
import { useMemo, useRef, useState, type ChangeEvent } from 'react';

import { DataTable } from '@/components/data-table';
import { FilterField, filterSelectClass, ListFilters } from '@/components/list-filters';
import { Page } from '@/components/page';
import { Pagination } from '@/components/pagination';
import { RecordActions } from '@/components/record-actions';
import { TrashToggle } from '@/components/trash-toggle';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { formatBytes, useFormatDateTime, useT } from '@/lib/i18n';
import { useListQuery } from '@/lib/list-query';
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
                        return <span className="text-zinc-400">—</span>;
                    }
                    return (
                        <div className="flex max-w-56 flex-col gap-1">
                            {usages.map((usage) =>
                                usage.href ? (
                                    <Link
                                        key={`${usage.type}-${usage.id}`}
                                        href={usage.href}
                                        className="truncate text-sm text-zinc-700 underline-offset-2 hover:underline"
                                        title={usage.label}
                                    >
                                        {usage.type === 'article' ? t('Article') : usage.type}: {usage.label}
                                    </Link>
                                ) : (
                                    <span key={`${usage.type}-${usage.id}`} className="truncate text-sm text-zinc-700">
                                        {usage.label}
                                    </span>
                                ),
                            )}
                        </div>
                    );
                },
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
                              <div className="flex items-center gap-2">
                                  {row.original.in_use ? (
                                      <Badge variant="outline" title={t('Remove references before deleting.')}>
                                          {t('In use')}
                                      </Badge>
                                  ) : null}
                                  <RecordActions
                                      href={`${base}/media/${row.original.id}`}
                                      name={row.original.name}
                                      canEdit={false}
                                      canDelete={!row.original.in_use}
                                      trash={trash}
                                  />
                              </div>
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
        try {
            for (const file of selected) {
                await uploadMediaFile(base, file, { source: 'library' });
            }
            toast.success(t('File uploaded.'));
            router.reload({ only: ['files'] });
        } catch {
            toast.error(t('Upload failed.'));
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
