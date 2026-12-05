import { Upload } from 'lucide-react';
import { useRef, type ChangeEvent, type ReactNode } from 'react';

import { Button } from '@/components/ui/button';
import { Progress } from '@/components/ui/progress';
import { useT } from '@/lib/i18n';
import { cn } from '@/lib/utils';

type FileUploadProps = {
    id?: string;
    accept?: string;
    multiple?: boolean;
    disabled?: boolean;
    className?: string;
    /** 0–100 while uploading; omit when idle. */
    progress?: number;
    label?: string;
    hint?: ReactNode;
    fileName?: string | null;
    onChange: (files: FileList | null) => void;
};

/** Styled file picker with an optional progress bar for uploads in flight. */
export function FileUpload({
    id,
    accept,
    multiple,
    disabled,
    className,
    progress,
    label,
    hint,
    fileName,
    onChange,
}: FileUploadProps) {
    const t = useT();
    const inputRef = useRef<HTMLInputElement>(null);

    function handleChange(event: ChangeEvent<HTMLInputElement>) {
        onChange(event.target.files);
    }

    return (
        <div className={cn('space-y-2', className)}>
            <input
                ref={inputRef}
                id={id}
                type="file"
                accept={accept}
                multiple={multiple}
                disabled={disabled}
                className="hidden"
                onChange={handleChange}
            />
            <div className="flex flex-wrap items-center gap-3">
                <Button type="button" variant="outline" disabled={disabled} onClick={() => inputRef.current?.click()}>
                    <Upload className="h-4 w-4" />
                    {label ?? t('Upload')}
                </Button>
                <span className="text-sm text-zinc-500 dark:text-zinc-400">{fileName || t('No file selected')}</span>
            </div>
            {hint ? <p className="text-xs text-zinc-500 dark:text-zinc-400">{hint}</p> : null}
            {typeof progress === 'number' ? <Progress value={progress} /> : null}
        </div>
    );
}
