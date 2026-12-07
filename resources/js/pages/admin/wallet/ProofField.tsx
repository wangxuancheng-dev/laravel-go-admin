import { useState } from 'react';

import { FieldError, TextField } from '@/components/form-fields';
import { MediaPicker } from '@/components/media-picker';
import { Button } from '@/components/ui/button';
import { useT } from '@/lib/i18n';
import { uploadErrorMessage, uploadMediaFile, type UploadedMedia } from '@/lib/media-upload';
import { useBase, useCan } from '@/lib/utils';

export function ProofField({
    kind,
    privateUpload,
    value,
    onChange,
    busy,
    onBusy,
    error,
}: {
    kind: 'deposit' | 'withdrawal';
    privateUpload: boolean;
    value: number | null;
    onChange: (id: number | null) => void;
    busy: boolean;
    onBusy: (busy: boolean) => void;
    error?: string;
}) {
    const t = useT();
    const base = useBase();
    const can = useCan();
    const [picker, setPicker] = useState(false);
    const [name, setName] = useState('');
    const [failure, setFailure] = useState('');
    function choose(file: UploadedMedia) {
        onChange(file.id);
        setName(file.name);
        setFailure('');
    }
    async function upload(file: File) {
        onBusy(true);
        setFailure('');
        onChange(null);
        try {
            choose(
                await uploadMediaFile(base, file, {
                    source: `wallet_${kind}`,
                    visibility: privateUpload ? 'private' : 'public',
                }),
            );
        } catch (e) {
            setFailure(uploadErrorMessage(t, e));
        } finally {
            onBusy(false);
        }
    }
    if (!can('media.view') && !can('media.manage')) return null;
    return (
        <div className="space-y-2 sm:col-span-2">
            {can('media.manage') && (
                <TextField
                    id={`${kind}-proof`}
                    label={t('Proof file')}
                    type="file"
                    disabled={busy}
                    hint={privateUpload ? undefined : t('Uploaded proof will be public to anyone with its link.')}
                    onChange={(e) => {
                        const file = e.target.files?.[0];
                        e.target.value = '';
                        if (file) void upload(file);
                    }}
                />
            )}
            <div className="flex flex-wrap items-center gap-2">
                {can('media.view') && (
                    <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => setPicker(true)}>
                        {t('Select proof from library')}
                    </Button>
                )}
                {value !== null && (
                    <>
                        <span className="text-sm">{name || `#${value}`}</span>
                        <Button
                            type="button"
                            size="sm"
                            variant="ghost"
                            onClick={() => {
                                onChange(null);
                                setName('');
                            }}
                        >
                            {t('Remove')}
                        </Button>
                    </>
                )}
            </div>
            <FieldError message={failure || error} />
            {picker && <MediaPicker open onOpenChange={setPicker} onSelect={choose} />}
        </div>
    );
}
