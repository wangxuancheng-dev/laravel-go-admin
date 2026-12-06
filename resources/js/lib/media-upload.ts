import { RequestError, requestJSON } from '@/lib/http';
import type { CursorPaginator } from '@/types';

const CHUNK_BYTES = 512 * 1024;
const CHUNK_THRESHOLD = 1024 * 1024;

/** `library`, or the type a module registered with `media.RegisterUsable` (e.g. `article`). */
export type MediaSource = string;

export type UploadedMedia = {
    id: number;
    name: string;
    mime: string;
    size: number;
    url: string;
    /** Stable Markdown URL (`media:{id}`); survives storage-disk changes. */
    ref: string;
    source?: string;
    visibility?: MediaVisibility;
    /** Describes an image for readers who can't see it; empty when not set. */
    alt?: string;
    /** Small copy for previews; absent when the file has none. */
    thumb_url?: string;
    /** Screen-sized copy of a large image; absent when the file itself is small enough. */
    medium_url?: string;
    /** The library already held these exact bytes, so nothing new was stored. */
    existing?: boolean;
    /** An image's pixels as shown; absent until its copies are made. */
    width?: number | null;
    height?: number | null;
    folder_id?: number | null;
    created_at?: string;
    user?: { id: number; name: string } | null;
};

/** Why an upload failed, for a toast: the server's reason when it refused the file. */
export function uploadErrorMessage(t: (key: string) => string, error: unknown): string {
    return error instanceof RequestError && error.status === 422 ? t(error.message) : t('Upload failed.');
}

export type MediaVisibility = 'public' | 'private';

export type UploadOptions = {
    source?: MediaSource;
    visibility?: MediaVisibility;
    folderId?: number;
    /** Alt text the new file starts with. */
    alt?: string;
    /** Replace this file's contents instead of adding a file; it keeps its id. */
    replaces?: number;
    onProgress?: (percent: number) => void;
};

function appendUploadFields(body: FormData, options: UploadOptions) {
    body.append('source', options.source ?? 'library');
    body.append('visibility', options.visibility ?? 'public');
    if (options.folderId) body.append('folder_id', String(options.folderId));
    if (options.alt) body.append('alt', options.alt);
    if (options.replaces) body.append('replaces', String(options.replaces));
}

export type MediaListQuery = {
    q?: string;
    kind?: 'image' | 'image_no_alt' | 'other' | '';
    /** A folder id, "none" for files in no folder, or "" for all. */
    folder?: string;
    /** Only the current user's uploads. */
    mine?: boolean;
    /** Only files no record uses. */
    unused?: boolean;
    /** Only these files, such as the ones a body refers to. */
    ids?: number[];
    /** Opaque cursor from a previous page (`next_cursor` / `prev_cursor`). */
    cursor?: string;
};

/** Lists media files from the session-authenticated media index (JSON, cursor pages). */
export async function listMediaFiles(
    base: string,
    query: MediaListQuery = {},
): Promise<CursorPaginator<UploadedMedia>> {
    const params = new URLSearchParams();
    if (query.q?.trim()) params.set('q', query.q.trim());
    if (query.kind) params.set('kind', query.kind);
    if (query.folder) params.set('folder', query.folder);
    if (query.mine) params.set('mine', '1');
    if (query.unused) params.set('used', '0');
    if (query.ids) params.set('ids', query.ids.join(','));
    if (query.cursor) params.set('cursor', query.cursor);
    const qs = params.toString();
    const result = await requestJSON<CursorPaginator<UploadedMedia>>(`${base}/media${qs ? `?${qs}` : ''}`);
    if (!result?.data) {
        throw new Error('Media list did not return a page.');
    }
    return result;
}

/** Uploads a file to the tenant media library and returns the stored record (JSON). */
export async function uploadMediaFile(base: string, file: File, options: UploadOptions = {}): Promise<UploadedMedia> {
    if (file.size > CHUNK_THRESHOLD) {
        return uploadMediaChunks(base, file, options);
    }
    options.onProgress?.(10);
    const body = new FormData();
    body.append('file', file);
    const url = options.replaces ? `${base}/media/${options.replaces}/replacement` : `${base}/media`;
    if (!options.replaces) appendUploadFields(body, options);
    const result = await requestJSON<UploadedMedia>(url, { method: 'POST', body });
    options.onProgress?.(100);
    if (!result?.ref && !result?.id) {
        throw new Error('Upload did not return a media ref.');
    }
    return {
        ...result,
        ref: result.ref || `media:${result.id}`,
    };
}

async function uploadMediaChunks(base: string, file: File, options: UploadOptions): Promise<UploadedMedia> {
    const uploadId = crypto.randomUUID();
    const total = Math.ceil(file.size / CHUNK_BYTES);
    for (let index = 0; index < total; index += 1) {
        const body = new FormData();
        body.append('upload_id', uploadId);
        body.append('index', String(index));
        body.append('total', String(total));
        body.append('name', file.name);
        appendUploadFields(body, options);
        body.append('chunk', file.slice(index * CHUNK_BYTES, (index + 1) * CHUNK_BYTES), file.name);
        const result = await requestJSON<{ complete?: boolean; file?: UploadedMedia }>(`${base}/media/chunks`, {
            method: 'POST',
            body,
        });
        options.onProgress?.(Math.round(((index + 1) / total) * 100));
        if (result?.complete) {
            if (!result.file?.id) {
                throw new Error('Chunk upload did not return a media file.');
            }
            return {
                ...result.file,
                ref: result.file.ref || `media:${result.file.id}`,
            };
        }
    }
    throw new Error('Chunk upload finished without a complete response.');
}

export type MediaFolderOption = { id: number; name: string };

/** Lists the library's folders, for filters outside the media page. */
export async function listMediaFolders(base: string): Promise<MediaFolderOption[]> {
    const result = await requestJSON<{ data: MediaFolderOption[] }>(`${base}/media-folders`);
    return result?.data ?? [];
}

// The start of a name a browser or screenshot tool gives an image (without
// its extension) that says nothing about it.
const genericImageName =
    /^(?:image|blob|clipboard|untitled|pasted ?image|img[_-]?\d+|screenshot|screen ?shot|snipaste|截图|屏幕截图|微信图片)(?:[\s_().\d-]|$)/i;

/**
 * Gives a pasted or dropped image with a meaningless name, such as image.png,
 * one from the record it goes into, title-date-time, and that title as its alt
 * text, so it can be found again among many. Other files keep their names.
 */
export function nameForRecord(file: File, title: string, now = new Date()): { file: File; alt?: string } {
    const clean = title
        .replace(/[\\/:*?"<>|\p{Cc}]+/gu, ' ')
        .replace(/\s+/g, ' ')
        .trim()
        .slice(0, 80);
    if (!clean || !genericImageName.test(file.name.replace(/\.[^.]+$/, ''))) return { file };
    const pad = (n: number) => String(n).padStart(2, '0');
    const stamp =
        `${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}` +
        `-${pad(now.getHours())}${pad(now.getMinutes())}${pad(now.getSeconds())}`;
    const extension = file.name.match(/\.[a-z0-9]+$/i)?.[0].toLowerCase() ?? '';
    return {
        file: new File([file], `${clean}-${stamp}${extension}`, { type: file.type, lastModified: file.lastModified }),
        alt: clean,
    };
}

/** The media ids a Markdown body refers to as `media:{id}`, in order. */
export function mediaRefIds(body: string): number[] {
    const ids = [...body.matchAll(/\(media:(\d+)\)/g)].map((match) => Number(match[1]));
    return [...new Set(ids)].slice(0, 100);
}

/** Pixel size, such as "1600×900", or "" when unknown. */
export function mediaDimensions(file: { width?: number | null; height?: number | null }): string {
    return file.width && file.height ? `${file.width}×${file.height}` : '';
}
