import { requestJSON } from '@/lib/http';

const CHUNK_BYTES = 512 * 1024;
const CHUNK_THRESHOLD = 1024 * 1024;

export type UploadedMedia = {
    id: number;
    name: string;
    mime: string;
    size: number;
    url: string;
};

/** Uploads a file to the tenant media library and returns the stored record (JSON). */
export async function uploadMediaFile(base: string, file: File): Promise<UploadedMedia> {
    if (file.size > CHUNK_THRESHOLD) {
        return uploadMediaChunks(base, file);
    }
    const body = new FormData();
    body.append('file', file);
    const result = await requestJSON<UploadedMedia>(`${base}/media`, { method: 'POST', body });
    if (!result?.url) {
        throw new Error('Upload did not return a URL.');
    }
    return result;
}

async function uploadMediaChunks(base: string, file: File): Promise<UploadedMedia> {
    const uploadId = crypto.randomUUID();
    const total = Math.ceil(file.size / CHUNK_BYTES);
    for (let index = 0; index < total; index += 1) {
        const body = new FormData();
        body.append('upload_id', uploadId);
        body.append('index', String(index));
        body.append('total', String(total));
        body.append('name', file.name);
        body.append('chunk', file.slice(index * CHUNK_BYTES, (index + 1) * CHUNK_BYTES), file.name);
        const result = await requestJSON<{ complete?: boolean; file?: UploadedMedia }>(`${base}/media/chunks`, {
            method: 'POST',
            body,
        });
        if (result?.complete) {
            if (!result.file?.url) {
                throw new Error('Chunk upload did not return a URL.');
            }
            return result.file;
        }
    }
    throw new Error('Chunk upload finished without a complete response.');
}
