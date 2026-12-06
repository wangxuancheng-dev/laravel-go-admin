import { useState, type ImgHTMLAttributes } from 'react';
import ReactMarkdown from 'react-markdown';
import rehypeSanitize from 'rehype-sanitize';
import remarkGfm from 'remark-gfm';

import { ImageLightbox, type LightboxImage } from '@/components/image-lightbox';
import { useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';

const previewClass = cn(
    'max-w-none text-sm leading-relaxed text-zinc-800 dark:text-zinc-200',
    '[&_:first-child]:mt-0 [&_:last-child]:mb-0',
    '[&_h1]:mt-4 [&_h1]:mb-2 [&_h1]:text-2xl [&_h1]:font-semibold [&_h1]:tracking-tight',
    '[&_h2]:mt-4 [&_h2]:mb-2 [&_h2]:text-xl [&_h2]:font-semibold',
    '[&_h3]:mt-3 [&_h3]:mb-2 [&_h3]:text-lg [&_h3]:font-semibold',
    '[&_p]:my-2',
    '[&_ul]:my-2 [&_ul]:list-disc [&_ul]:pl-5',
    '[&_ol]:my-2 [&_ol]:list-decimal [&_ol]:pl-5',
    '[&_li]:my-0.5',
    '[&_blockquote]:my-2 [&_blockquote]:border-l-2 [&_blockquote]:border-zinc-200 dark:border-zinc-800 [&_blockquote]:pl-3 [&_blockquote]:text-zinc-600 dark:text-zinc-400 dark:[&_blockquote]:border-zinc-700 dark:[&_blockquote]:text-zinc-400',
    '[&_a]:font-medium [&_a]:text-zinc-900 dark:text-zinc-50 [&_a]:underline [&_a]:underline-offset-2 dark:[&_a]:text-zinc-100',
    '[&_code]:rounded [&_code]:bg-zinc-100 dark:bg-zinc-800 [&_code]:px-1 [&_code]:py-0.5 [&_code]:font-mono [&_code]:text-[0.85em] dark:[&_code]:bg-zinc-800',
    '[&_pre]:my-3 [&_pre]:overflow-x-auto [&_pre]:rounded-lg [&_pre]:bg-zinc-900 [&_pre]:p-3 [&_pre]:text-zinc-50',
    '[&_pre_code]:bg-transparent [&_pre_code]:p-0 [&_pre_code]:text-inherit',
    '[&_hr]:my-4 [&_hr]:border-zinc-200 dark:border-zinc-800 dark:[&_hr]:border-zinc-800',
    '[&_table]:my-3 [&_table]:w-full [&_table]:border-collapse [&_table]:text-left',
    '[&_th]:border [&_th]:border-zinc-200 dark:border-zinc-800 [&_th]:bg-zinc-50 dark:bg-zinc-900 [&_th]:px-2 [&_th]:py-1 dark:[&_th]:border-zinc-700 dark:[&_th]:bg-zinc-800',
    '[&_td]:border [&_td]:border-zinc-200 dark:border-zinc-800 [&_td]:px-2 [&_td]:py-1 dark:[&_td]:border-zinc-700',
);

/** Rewrite media:{id} Markdown URLs before sanitize (it drops unknown schemes). */
function withResolvedMediaUrls(value: string, mediaUrls?: Record<string, string>) {
    if (!mediaUrls || Object.keys(mediaUrls).length === 0) {
        return value;
    }
    return value.replace(/\(media:(\d+)\)/g, (match, id: string) => {
        const url = mediaUrls[id];
        return url ? `(${url})` : match;
    });
}

/** Safe Markdown → HTML preview used by MarkdownField and anywhere else we show body text. */
export function MarkdownPreview({
    value,
    className,
    mediaUrls,
}: {
    value: string;
    className?: string;
    /** Maps media file id → current public URL for `media:{id}` refs. */
    mediaUrls?: Record<string, string>;
}) {
    const t = useT();
    const [lightbox, setLightbox] = useState<LightboxImage | null>(null);
    const rendered = withResolvedMediaUrls(value, mediaUrls);

    return (
        <>
            <div className={cn(previewClass, className)}>
                <ReactMarkdown
                    remarkPlugins={[remarkGfm]}
                    rehypePlugins={[rehypeSanitize]}
                    components={{
                        img: ({ src, alt, ...props }: ImgHTMLAttributes<HTMLImageElement>) => {
                            if (!src || typeof src !== 'string' || src.startsWith('media:')) return null;
                            return (
                                <button
                                    type="button"
                                    className="my-3 block max-w-full cursor-zoom-in rounded-lg border border-zinc-200 dark:border-zinc-800 p-0 text-left"
                                    onClick={() => setLightbox({ url: src, name: alt || t('Preview') })}
                                    aria-label={t('Enlarge image')}
                                >
                                    <img
                                        {...props}
                                        src={src}
                                        alt={alt ?? ''}
                                        loading="lazy"
                                        decoding="async"
                                        className="max-h-80 max-w-full rounded-lg"
                                    />
                                </button>
                            );
                        },
                    }}
                >
                    {rendered}
                </ReactMarkdown>
            </div>
            <ImageLightbox image={lightbox} onClose={() => setLightbox(null)} />
        </>
    );
}
