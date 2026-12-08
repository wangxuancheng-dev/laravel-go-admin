import { Bold, Heading2, ImagePlus, Images, Italic, Link2 } from 'lucide-react';
import { useRef, useState, type ChangeEvent, type ClipboardEvent, type DragEvent } from 'react';

import { FieldError } from '@/components/form-fields';
import { MarkdownPreview } from '@/components/markdown-preview';
import { MediaPicker } from '@/components/media-picker';
import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import { useT } from '@/lib/i18n';
import {
    mediaRefIds,
    type MediaSource,
    nameForRecord,
    uploadErrorMessage,
    uploadMediaFile,
    type UploadedMedia,
} from '@/lib/media-upload';
import { toast } from '@/lib/toast';
import { cn, useBase, useCan } from '@/lib/utils';

type Mode = 'write' | 'preview' | 'split';

type MarkdownFieldProps = {
    id: string;
    label: string;
    value: string;
    onChange: (value: string) => void;
    error?: string;
    hint?: string;
    disabled?: boolean;
    rows?: number;
    className?: string;
    /** Existing `media:{id}` → public URL map from the server (edit form). */
    mediaUrls?: Record<string, string>;
    /** Upload source recorded on images added here: the record's registered media usable type. */
    mediaSource?: MediaSource;
    /** The record's title: names pasted images like image.png after it, and is their alt text. */
    imageTitle?: string;
    /** When false, hide library upload/browse even if the user has media permissions. */
    allowMedia?: boolean;
};

function wrapSelection(value: string, start: number, end: number, before: string, after: string, placeholder: string) {
    const selected = value.slice(start, end) || placeholder;
    const next = value.slice(0, start) + before + selected + after + value.slice(end);
    const cursor = start + before.length + selected.length;
    return { next, selectionStart: start + before.length, selectionEnd: cursor };
}

/** Markdown editor with write/preview/split modes, toolbar, and media-library image upload. */
export function MarkdownField({
    id,
    label,
    value,
    onChange,
    error,
    hint,
    disabled,
    rows = 14,
    className,
    mediaUrls,
    mediaSource = 'library',
    imageTitle = '',
    allowMedia = true,
}: MarkdownFieldProps) {
    const t = useT();
    const base = useBase();
    const can = useCan();
    const canUpload = allowMedia && can('media.manage');
    const canBrowse = allowMedia && can('media.view');
    const textareaRef = useRef<HTMLTextAreaElement>(null);
    const fileRef = useRef<HTMLInputElement>(null);
    const [mode, setMode] = useState<Mode>('split');
    const [uploading, setUploading] = useState(false);
    const [pickerOpen, setPickerOpen] = useState(false);
    const [uploadedUrls, setUploadedUrls] = useState<Record<string, string>>({});
    const resolvedMediaUrls = { ...mediaUrls, ...uploadedUrls };

    function applyWrap(before: string, after: string, placeholder: string) {
        const el = textareaRef.current;
        const start = el?.selectionStart ?? value.length;
        const end = el?.selectionEnd ?? value.length;
        const result = wrapSelection(value, start, end, before, after, placeholder);
        onChange(result.next);
        requestAnimationFrame(() => {
            el?.focus();
            el?.setSelectionRange(result.selectionStart, result.selectionEnd);
        });
    }

    function insertAtCursor(snippet: string) {
        const el = textareaRef.current;
        const start = el?.selectionStart ?? value.length;
        const end = el?.selectionEnd ?? value.length;
        const next = value.slice(0, start) + snippet + value.slice(end);
        onChange(next);
        requestAnimationFrame(() => {
            const pos = start + snippet.length;
            el?.focus();
            el?.setSelectionRange(pos, pos);
        });
    }

    function insertMedia(file: UploadedMedia) {
        const alt = (file.alt || file.name.replace(/\.[^.]+$/, '')).replace(/[[\]]/g, '');
        const ref = file.ref || `media:${file.id}`;
        const preview = file.medium_url || file.url;
        if (preview) {
            setUploadedUrls((prev) => ({ ...prev, [String(file.id)]: preview }));
        }
        insertAtCursor(`\n![${alt}](${ref})\n`);
    }

    async function handleImageFiles(files: FileList | File[] | null) {
        if (!files || !canUpload || disabled) return;
        const images = [...files].filter((file) => file.type.startsWith('image/'));
        if (!images.length) {
            toast.error(t('Choose an image file.'));
            return;
        }
        setUploading(true);
        try {
            for (const file of images) {
                const named = nameForRecord(file, imageTitle);
                const uploaded = await uploadMediaFile(base, named.file, { source: mediaSource, alt: named.alt });
                insertMedia(uploaded);
            }
        } catch (error) {
            toast.error(uploadErrorMessage(t, error));
        } finally {
            setUploading(false);
            if (fileRef.current) fileRef.current.value = '';
        }
    }

    function onDrop(event: DragEvent<HTMLTextAreaElement>) {
        if (!canUpload || disabled) return;
        const files = event.dataTransfer.files;
        if (![...files].some((file) => file.type.startsWith('image/'))) return;
        event.preventDefault();
        void handleImageFiles(files);
    }

    function onPaste(event: ClipboardEvent<HTMLTextAreaElement>) {
        if (!canUpload || disabled) return;
        const files = [...(event.clipboardData.files ?? [])].filter((file) => file.type.startsWith('image/'));
        if (!files.length) return;
        event.preventDefault();
        void handleImageFiles(files);
    }

    const showWrite = mode === 'write' || mode === 'split';
    const showPreview = mode === 'preview' || mode === 'split';

    return (
        <div className={cn('space-y-2', className)}>
            <div className="flex flex-wrap items-center justify-between gap-2">
                <Label htmlFor={id}>{label}</Label>
                <div className="flex rounded-lg bg-zinc-100 dark:bg-zinc-800 p-1">
                    {(
                        [
                            ['write', t('Write')],
                            ['split', t('Split')],
                            ['preview', t('Preview')],
                        ] as const
                    ).map(([valueMode, text]) => (
                        <button
                            key={valueMode}
                            type="button"
                            className={cn(
                                'rounded-md px-2.5 py-1 text-xs font-medium transition-colors',
                                mode === valueMode
                                    ? 'bg-white dark:bg-zinc-950 text-zinc-900 dark:text-zinc-50 shadow-sm'
                                    : 'text-zinc-500 dark:text-zinc-400 hover:text-zinc-800 dark:hover:text-zinc-200',
                            )}
                            onClick={() => setMode(valueMode)}
                        >
                            {text}
                        </button>
                    ))}
                </div>
            </div>

            <div className="overflow-hidden rounded-md border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900 shadow-sm">
                {showWrite ? (
                    <div className="flex flex-wrap items-center gap-1 border-b border-zinc-200 dark:border-zinc-800 bg-zinc-50 dark:bg-zinc-900 px-2 py-1.5">
                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            className="h-8 px-2"
                            disabled={disabled}
                            aria-label={t('Bold')}
                            onClick={() => applyWrap('**', '**', t('bold text'))}
                        >
                            <Bold className="h-4 w-4" />
                        </Button>
                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            className="h-8 px-2"
                            disabled={disabled}
                            aria-label={t('Italic')}
                            onClick={() => applyWrap('*', '*', t('italic text'))}
                        >
                            <Italic className="h-4 w-4" />
                        </Button>
                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            className="h-8 px-2"
                            disabled={disabled}
                            aria-label={t('Heading')}
                            onClick={() => applyWrap('## ', '', t('Heading'))}
                        >
                            <Heading2 className="h-4 w-4" />
                        </Button>
                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            className="h-8 px-2"
                            disabled={disabled}
                            aria-label={t('Link')}
                            onClick={() => applyWrap('[', '](https://)', t('link text'))}
                        >
                            <Link2 className="h-4 w-4" />
                        </Button>
                        {canUpload ? (
                            <>
                                <input
                                    ref={fileRef}
                                    type="file"
                                    accept="image/*"
                                    className="hidden"
                                    multiple
                                    disabled={disabled || uploading}
                                    onChange={(event: ChangeEvent<HTMLInputElement>) =>
                                        void handleImageFiles(event.target.files)
                                    }
                                />
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="sm"
                                    className="h-8 px-2"
                                    disabled={disabled || uploading}
                                    aria-label={t('Insert image')}
                                    onClick={() => fileRef.current?.click()}
                                >
                                    <ImagePlus className="h-4 w-4" />
                                    <span className="text-xs">{uploading ? t('Uploading…') : t('Image')}</span>
                                </Button>
                            </>
                        ) : null}
                        {canBrowse ? (
                            <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                className="h-8 px-2"
                                disabled={disabled}
                                aria-label={t('From library')}
                                onClick={() => setPickerOpen(true)}
                            >
                                <Images className="h-4 w-4" />
                                <span className="text-xs">{t('Library')}</span>
                            </Button>
                        ) : null}
                    </div>
                ) : null}

                <div className={cn(mode === 'split' ? 'grid md:grid-cols-2' : 'grid grid-cols-1')}>
                    {showWrite ? (
                        <Textarea
                            ref={textareaRef}
                            id={id}
                            value={value}
                            disabled={disabled}
                            rows={rows}
                            aria-invalid={Boolean(error)}
                            onChange={(event) => onChange(event.target.value)}
                            onDrop={onDrop}
                            onDragOver={(event) => {
                                if (canUpload) event.preventDefault();
                            }}
                            onPaste={onPaste}
                            className={cn(
                                'min-h-64 rounded-none border-0 font-mono text-sm shadow-none focus-visible:ring-0',
                                mode === 'split' &&
                                    'md:border-r md:border-zinc-200 dark:border-zinc-800 dark:md:border-zinc-800',
                            )}
                            placeholder={t('Write Markdown…')}
                        />
                    ) : null}
                    {showPreview ? (
                        <div
                            className={cn(
                                'min-h-64 overflow-auto bg-zinc-50 dark:bg-zinc-900/60 p-4',
                                mode === 'preview' && 'bg-white dark:bg-zinc-950',
                            )}
                        >
                            {value.trim() ? (
                                <MarkdownPreview value={value} mediaUrls={resolvedMediaUrls} />
                            ) : (
                                <p className="text-sm text-zinc-400 dark:text-zinc-500">
                                    {t('Nothing to preview yet.')}
                                </p>
                            )}
                        </div>
                    ) : null}
                </div>
            </div>

            {hint ? <p className="text-xs text-zinc-500 dark:text-zinc-400">{hint}</p> : null}
            {canUpload && !hint ? (
                <p className="text-xs text-zinc-500 dark:text-zinc-400">
                    {t('Paste or drop images to upload them to the media library.')}
                </p>
            ) : null}
            <FieldError message={error} />
            {canBrowse ? (
                <MediaPicker
                    open={pickerOpen}
                    onOpenChange={setPickerOpen}
                    onSelect={insertMedia}
                    bodyIds={mediaRefIds(value)}
                />
            ) : null}
        </div>
    );
}
