import { router, useForm } from '@inertiajs/react';
import { Trash2 } from 'lucide-react';
import { useEffect, useRef, useState, type ChangeEvent, type FormEvent } from 'react';

import { useConfirm } from '@/components/confirm-dialog';
import { CopyButton } from '@/components/copy-button';
import { FieldError, SelectField, TextField } from '@/components/form-fields';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogFooter, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { RequestError, requestJSON } from '@/lib/http';
import { useFormatDateTime, useT } from '@/lib/i18n';
import { uploadErrorMessage, uploadMediaFile } from '@/lib/media-upload';
import { toast } from '@/lib/toast';

export type MediaFolder = { id: number; name: string; files_count?: number };

export type EditableMedia = {
    id: number;
    name: string;
    mime: string;
    width?: number | null;
    height?: number | null;
    alt?: string;
    folder_id?: number | null;
    visibility?: 'public' | 'private';
    in_use?: boolean;
};

const noFolder = 'none';

function folderOptions(t: (key: string) => string, folders: MediaFolder[]) {
    return [
        { value: noFolder, label: t('No folder') },
        ...folders.map((f) => ({ value: String(f.id), label: f.name })),
    ];
}

/** Name, alt text, folder and visibility of one file. */
export function MediaEditDialog({
    base,
    file,
    folders,
    protectedFiles = true,
    onClose,
}: {
    base: string;
    file: EditableMedia | null;
    folders: MediaFolder[];
    /** The plan allows making files private; a file that already is may stay so. */
    protectedFiles?: boolean;
    onClose: () => void;
}) {
    const t = useT();
    const form = useForm({ name: '', alt: '', folder: noFolder, visibility: 'public' });
    const canBePrivate = protectedFiles || file?.visibility === 'private';
    const replaceInput = useRef<HTMLInputElement>(null);
    const [replacing, setReplacing] = useState(false);

    async function replace(event: ChangeEvent<HTMLInputElement>) {
        const next = event.target.files?.[0];
        event.target.value = '';
        if (!file || !next) return;
        setReplacing(true);
        try {
            await uploadMediaFile(base, next, { replaces: file.id });
            toast.success(t('File replaced.'));
            onClose();
            router.reload({ only: ['files', 'storage'] });
        } catch (error) {
            toast.error(uploadErrorMessage(t, error));
        } finally {
            setReplacing(false);
        }
    }

    useEffect(() => {
        if (!file) return;
        form.setData({
            name: file.name,
            alt: file.alt ?? '',
            folder: file.folder_id ? String(file.folder_id) : noFolder,
            visibility: file.visibility ?? 'public',
        });
        form.clearErrors();
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [file]);

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!file) return;
        form.transform(({ folder, ...data }) => ({
            ...data,
            folder_id: folder === noFolder ? null : Number(folder),
        }));
        form.put(`${base}/media/${file.id}`, { preserveScroll: true, onSuccess: onClose });
    }

    return (
        <Dialog open={file !== null} onOpenChange={(open) => !open && onClose()}>
            <DialogContent className="sm:max-w-md" aria-describedby={undefined}>
                <DialogTitle>{t('Edit file')}</DialogTitle>
                <form onSubmit={submit} className="space-y-4">
                    <TextField
                        id="media-name"
                        label={t('Name')}
                        value={form.data.name}
                        onChange={(e) => form.setData('name', e.target.value)}
                        error={form.errors.name}
                        required
                    />
                    {file?.mime.startsWith('image/') ? (
                        <TextField
                            id="media-alt"
                            label={t('Alt text')}
                            hint={t('Describes the image for screen readers and search engines.')}
                            value={form.data.alt}
                            onChange={(e) => form.setData('alt', e.target.value)}
                            error={form.errors.alt}
                        />
                    ) : null}
                    <SelectField
                        id="media-folder"
                        label={t('Folder')}
                        value={form.data.folder}
                        onChange={(value) => form.setData('folder', value)}
                        options={folderOptions(t, folders)}
                        error={(form.errors as Record<string, string>).folder_id}
                    />
                    <SelectField
                        id="media-visibility"
                        label={t('Visibility')}
                        value={form.data.visibility}
                        onChange={(value) => form.setData('visibility', value)}
                        options={[
                            { value: 'public', label: t('Public') },
                            ...(canBePrivate ? [{ value: 'private', label: t('Private') }] : []),
                        ]}
                        hint={
                            file?.in_use && file.visibility === 'public'
                                ? t('Files in use stay public.')
                                : t('Making an image public removes its camera metadata, such as location.')
                        }
                        error={form.errors.visibility}
                    />
                    <div className="space-y-1.5 border-t border-zinc-100 pt-4 dark:border-zinc-800">
                        <input
                            ref={replaceInput}
                            type="file"
                            className="hidden"
                            accept={file?.mime.startsWith('image/') ? 'image/*' : undefined}
                            onChange={replace}
                        />
                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            disabled={replacing}
                            onClick={() => replaceInput.current?.click()}
                        >
                            {replacing ? t('Uploading…') : t('Replace file…')}
                        </Button>
                        <p className="text-xs text-zinc-500 dark:text-zinc-400">
                            {t('Everything that uses this file shows the new one. Its old link stops working.')}
                        </p>
                    </div>
                    <DialogFooter>
                        <Button type="button" variant="outline" onClick={onClose}>
                            {t('Cancel')}
                        </Button>
                        <Button type="submit" disabled={form.processing || replacing}>
                            {t('Save')}
                        </Button>
                    </DialogFooter>
                </form>
            </DialogContent>
        </Dialog>
    );
}

type Share = { id: number; expires_at: string; user?: { name: string } | null };

const shareHours = [
    { value: '1', label: '1 hour' },
    { value: '24', label: '1 day' },
    { value: '168', label: '7 days' },
    { value: '720', label: '30 days' },
];

/** Time-limited links that open one private file without signing in. */
export function MediaShareDialog({
    base,
    file,
    onClose,
}: {
    base: string;
    file: { id: number; name: string } | null;
    onClose: () => void;
}) {
    const t = useT();
    const formatDateTime = useFormatDateTime();
    const [hours, setHours] = useState('24');
    const [shares, setShares] = useState<Share[]>([]);
    const [link, setLink] = useState('');
    const [busy, setBusy] = useState(false);

    async function load(id: number) {
        const result = await requestJSON<{ data: Share[] }>(`${base}/media/${id}/shares`);
        setShares(result?.data ?? []);
    }

    useEffect(() => {
        setLink('');
        setShares([]);
        if (file) void load(file.id).catch(() => toast.error(t('Could not load share links.')));
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [file]);

    async function create() {
        if (!file) return;
        setBusy(true);
        try {
            const created = await requestJSON<{ url: string }>(`${base}/media/${file.id}/shares`, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ hours: Number(hours) }),
            });
            setLink(created?.url ?? '');
            await load(file.id);
        } catch (error) {
            toast.error(
                error instanceof RequestError && error.status === 422
                    ? t(error.message)
                    : t('Could not create the link.'),
            );
        } finally {
            setBusy(false);
        }
    }

    async function revoke(share: Share) {
        if (!file) return;
        setBusy(true);
        try {
            await requestJSON(`${base}/media-shares/${share.id}`, { method: 'DELETE' });
            toast.success(t('Link revoked.'));
            await load(file.id);
        } catch {
            toast.error(t('Could not revoke the link.'));
        } finally {
            setBusy(false);
        }
    }

    return (
        <Dialog open={file !== null} onOpenChange={(open) => !open && onClose()}>
            <DialogContent className="sm:max-w-lg" aria-describedby={undefined}>
                <DialogTitle>{t('Share "{name}"', { name: file?.name ?? '' })}</DialogTitle>
                <div className="mt-4 space-y-4">
                    <div className="flex items-end gap-2">
                        <div className="flex-1">
                            <SelectField
                                id="share-hours"
                                label={t('Link works for')}
                                value={hours}
                                onChange={setHours}
                                options={shareHours.map((option) => ({
                                    value: option.value,
                                    label: t(option.label),
                                }))}
                            />
                        </div>
                        <Button type="button" disabled={busy} onClick={create}>
                            {t('Create link')}
                        </Button>
                    </div>
                    {link ? (
                        <div className="space-y-2">
                            <Label htmlFor="share-link">{t('Share link')}</Label>
                            <div className="flex gap-2">
                                <Input id="share-link" readOnly value={link} onFocus={(e) => e.target.select()} />
                                <CopyButton value={link} />
                            </div>
                            <p className="text-xs text-zinc-500 dark:text-zinc-400">
                                {t("Copy it now: the link can't be shown again.")}
                            </p>
                        </div>
                    ) : null}
                    {shares.length > 0 ? (
                        <ul className="divide-y divide-zinc-100 rounded-md border border-zinc-200 dark:divide-zinc-800 dark:border-zinc-800">
                            {shares.map((share) => (
                                <li
                                    key={share.id}
                                    className="flex items-center justify-between gap-3 px-3 py-2 text-sm"
                                >
                                    <span className="text-zinc-600 dark:text-zinc-400">
                                        {t('Expires {time}', { time: formatDateTime(share.expires_at) })}
                                        {share.user ? ` · ${share.user.name}` : ''}
                                    </span>
                                    <Button size="sm" variant="ghost" disabled={busy} onClick={() => revoke(share)}>
                                        {t('Revoke')}
                                    </Button>
                                </li>
                            ))}
                        </ul>
                    ) : null}
                </div>
            </DialogContent>
        </Dialog>
    );
}

/** Create, rename and delete folders. */
export function MediaFoldersDialog({
    base,
    folders,
    open,
    onOpenChange,
}: {
    base: string;
    folders: MediaFolder[];
    open: boolean;
    onOpenChange: (open: boolean) => void;
}) {
    const t = useT();
    const confirm = useConfirm();
    const form = useForm({ name: '' });
    const [names, setNames] = useState<Record<number, string>>({});
    const [errors, setErrors] = useState<Record<number, string>>({});

    function create(event: FormEvent) {
        event.preventDefault();
        form.post(`${base}/media-folders`, { preserveScroll: true, onSuccess: () => form.reset() });
    }

    function rename(folder: MediaFolder) {
        const name = names[folder.id];
        if (name === undefined || name === folder.name) return;
        router.put(
            `${base}/media-folders/${folder.id}`,
            { name },
            {
                preserveScroll: true,
                onSuccess: () => setErrors((prev) => ({ ...prev, [folder.id]: '' })),
                onError: (errs) => setErrors((prev) => ({ ...prev, [folder.id]: errs.name ?? '' })),
            },
        );
    }

    async function destroy(folder: MediaFolder) {
        const ok = await confirm({
            title: t('Delete folder "{name}"?', { name: folder.name }),
            description: t('Its files stay in the library, in no folder.'),
            confirmLabel: t('Delete'),
            destructive: true,
        });
        if (ok) router.delete(`${base}/media-folders/${folder.id}`, { preserveScroll: true });
    }

    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent className="sm:max-w-md" aria-describedby={undefined}>
                <DialogTitle>{t('Folders')}</DialogTitle>
                <form onSubmit={create} className="space-y-1.5">
                    <div className="flex gap-2">
                        <Input
                            value={form.data.name}
                            onChange={(e) => form.setData('name', e.target.value)}
                            placeholder={t('New folder name')}
                            aria-label={t('New folder name')}
                            maxLength={100}
                        />
                        <Button type="submit" disabled={form.processing || !form.data.name.trim()}>
                            {t('Create')}
                        </Button>
                    </div>
                    <FieldError message={form.errors.name} />
                </form>
                {folders.length > 0 ? (
                    <ul className="max-h-72 space-y-2 overflow-y-auto">
                        {folders.map((folder) => (
                            <li key={folder.id} className="space-y-1">
                                <div className="flex items-center gap-2">
                                    <Input
                                        value={names[folder.id] ?? folder.name}
                                        onChange={(e) => setNames((prev) => ({ ...prev, [folder.id]: e.target.value }))}
                                        onBlur={() => rename(folder)}
                                        onKeyDown={(e) => {
                                            if (e.key === 'Enter') {
                                                e.preventDefault();
                                                rename(folder);
                                            }
                                        }}
                                        aria-label={t('Folder name')}
                                        maxLength={100}
                                    />
                                    <span className="w-14 shrink-0 text-right text-xs text-zinc-500 dark:text-zinc-400">
                                        {t('{count} files', { count: folder.files_count ?? 0 })}
                                    </span>
                                    <Button
                                        type="button"
                                        size="sm"
                                        variant="ghost"
                                        aria-label={t('Delete')}
                                        onClick={() => destroy(folder)}
                                    >
                                        <Trash2 className="h-4 w-4" />
                                    </Button>
                                </div>
                                <FieldError message={errors[folder.id]} />
                            </li>
                        ))}
                    </ul>
                ) : null}
            </DialogContent>
        </Dialog>
    );
}
