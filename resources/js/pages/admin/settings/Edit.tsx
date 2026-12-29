import { useForm, usePage } from '@inertiajs/react';
import type { FormEvent, MouseEvent } from 'react';
import { useEffect, useRef, useState } from 'react';

import { BackToTop } from '@/components/back-to-top';
import { ColorSwatches } from '@/components/color-swatches';
import { SelectField, SwitchField, TextareaField, TextField, FieldError } from '@/components/form-fields';
import { ImageCropDialog } from '@/components/image-crop-dialog';
import { MediaPicker } from '@/components/media-picker';
import { ModuleSections, moduleSectionId, type Section } from '@/components/module-sections';
import { Page } from '@/components/page';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Label } from '@/components/ui/label';
import { useUnsavedChanges } from '@/lib/form-guards';
import { applyBrandColor } from '@/lib/brand';
import { localeOptions, useT } from '@/lib/i18n';
import { uploadErrorMessage, uploadMediaFile, type UploadedMedia } from '@/lib/media-upload';
import { scrollMainToId } from '@/lib/scroll-main';
import { coerceTimezone, timezoneSelectOptions } from '@/lib/timezone';
import { cn, useBase, useCan } from '@/lib/utils';
import type { SharedProps } from '@/types';

type SettingsMap = {
    site_name: string;
    site_description?: string;
    privacy_url?: string;
    support_email: string;
    default_timezone: string;
    default_locale?: string;
    logo_media_id?: string;
    brand_color?: string;
    search_indexing?: string;
};

function parseLogoID(raw?: string): number | null {
    if (!raw) return null;
    const id = Number(raw);
    return Number.isInteger(id) && id > 0 ? id : null;
}

type Watermark = {
    text: string;
    position: 'bottom-right' | 'tiled';
    opacity: number;
    viewer: boolean;
    logo: boolean;
};

export default function SettingsEdit({
    settings,
    logo_url: initialLogoURL,
    watermark,
    watermark_enabled: watermarkEnabled,
    branding_media: brandingMedia = true,
    sections,
}: {
    settings: SettingsMap;
    logo_url?: string | null;
    watermark: Watermark;
    watermark_enabled: boolean;
    branding_media?: boolean;
    sections: Section[];
}) {
    const t = useT();
    const can = useCan();
    const base = useBase();
    const { props } = usePage<SharedProps>();
    const fileInput = useRef<HTMLInputElement>(null);
    const [pickerOpen, setPickerOpen] = useState(false);
    const [uploading, setUploading] = useState(false);
    const [previewURL, setPreviewURL] = useState(initialLogoURL ?? '');
    const [cropSrc, setCropSrc] = useState<string | null>(null);
    const [cropOpen, setCropOpen] = useState(false);
    const cropObjectURL = useRef<string | null>(null);
    // Empty DB value falls back to the shared console name (APP_NAME) so the form matches the shell.
    const form = useForm({
        site_name: settings.site_name || props.name || '',
        site_description: settings.site_description ?? '',
        privacy_url: settings.privacy_url ?? '',
        support_email: settings.support_email ?? '',
        default_timezone: coerceTimezone(settings.default_timezone),
        default_locale: settings.default_locale || 'en',
        logo_media_id: parseLogoID(settings.logo_media_id),
        brand_color: settings.brand_color ?? '',
        search_indexing: settings.search_indexing === '1',
    });
    useUnsavedChanges(form.isDirty && !form.processing);
    const editable = can('settings.manage');

    // Preview the picked colour across the console; leaving the page puts back
    // the colour the page wore (the user's own accent may differ).
    const savedBrandColor = useRef(props.accent);
    savedBrandColor.current = props.accent;
    useEffect(() => {
        applyBrandColor(form.data.brand_color);
        return () => applyBrandColor(savedBrandColor.current);
    }, [form.data.brand_color]);

    useEffect(() => {
        return () => {
            if (cropObjectURL.current) {
                URL.revokeObjectURL(cropObjectURL.current);
            }
        };
    }, []);

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put(`${base}/settings`, { onSuccess: () => form.setDefaults() });
    }

    function setLogo(id: number | null, url: string) {
        form.setData('logo_media_id', id);
        setPreviewURL(url);
    }

    function openCrop(src: string, revoke?: string) {
        if (cropObjectURL.current) {
            URL.revokeObjectURL(cropObjectURL.current);
            cropObjectURL.current = null;
        }
        if (revoke) {
            cropObjectURL.current = revoke;
        }
        setCropSrc(src);
        setCropOpen(true);
    }

    function onPickFile(fileList: FileList | null) {
        const file = fileList?.[0];
        if (!file || !editable || uploading) return;
        const objectURL = URL.createObjectURL(file);
        openCrop(objectURL, objectURL);
        if (fileInput.current) fileInput.current.value = '';
    }

    function onPickLibrary(file: UploadedMedia) {
        openCrop(file.url || file.thumb_url || '');
    }

    async function uploadCropped(file: File) {
        if (!editable || uploading) return;
        setUploading(true);
        try {
            const uploaded = await uploadMediaFile(base, file, { source: 'workspace' });
            setLogo(uploaded.id, uploaded.thumb_url || uploaded.url);
        } catch (error) {
            form.setError('logo_media_id', uploadErrorMessage(t, error));
        } finally {
            setUploading(false);
        }
    }

    const workspaceLabel = brandingMedia ? t('Workspace') : t('Console');
    const jumps = [
        { id: 'settings-branding', label: t('Branding') },
        { id: 'settings-workspace', label: workspaceLabel },
        ...(watermarkEnabled ? [{ id: 'settings-watermark', label: t('Image watermark') }] : []),
        ...sections.map((section) => ({
            id: moduleSectionId('settings', section.module),
            label: t(section.label || section.module),
        })),
    ];

    const [activeJump, setActiveJump] = useState(jumps[0]?.id ?? '');
    // Sticky section nav height + a little air so the target isn't flush under it.
    const sectionScrollGap = 56;

    useEffect(() => {
        const hash = window.location.hash.replace(/^#/, '');
        if (!hash || !jumps.some((jump) => jump.id === hash)) return;
        setActiveJump(hash);
        // Hash targets the document; the shell scrolls inside <main>.
        requestAnimationFrame(() => scrollMainToId(hash, 'auto', sectionScrollGap));
        // jumps is rebuilt each render from props; only re-run on mount / hash.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    function goToSection(event: MouseEvent<HTMLAnchorElement>, id: string) {
        event.preventDefault();
        setActiveJump(id);
        const url = `${window.location.pathname}${window.location.search}#${id}`;
        window.history.replaceState(window.history.state, '', url);
        scrollMainToId(id, 'smooth', sectionScrollGap);
    }

    return (
        <Page title={t('Settings')}>
            {/* Bottom pad so a short last section can sit at the top of <main> without a blank cliff. */}
            <div className="pb-[min(40vh,16rem)]">
                {jumps.length > 1 ? (
                    <nav
                        aria-label={t('Settings sections')}
                        className="sticky top-0 z-20 -mx-4 mb-4 flex flex-wrap items-center gap-2 border-b border-zinc-200/80 bg-zinc-50/95 px-4 py-2.5 backdrop-blur md:-mx-6 md:px-6 dark:border-zinc-800/80 dark:bg-zinc-900/95"
                    >
                        {jumps.map((jump) => (
                            <a
                                key={jump.id}
                                href={`#${jump.id}`}
                                onClick={(event) => goToSection(event, jump.id)}
                                className={cn(
                                    'rounded-md border px-2.5 py-1 text-sm',
                                    activeJump === jump.id
                                        ? 'border-primary bg-primary text-primary-foreground'
                                        : 'border-zinc-200 bg-white text-zinc-700 hover:bg-zinc-50 dark:border-zinc-800 dark:bg-zinc-950 dark:text-zinc-300 dark:hover:bg-zinc-900',
                                )}
                            >
                                {jump.label}
                            </a>
                        ))}
                    </nav>
                ) : null}
                <form className="space-y-6" onSubmit={submit}>
                    <Card id="settings-branding">
                        <CardHeader>
                            <CardTitle>{t('Branding')}</CardTitle>
                        </CardHeader>
                        <CardContent className="max-w-xl space-y-4">
                            <TextField
                                id="site_name"
                                label={t('Site name')}
                                required
                                disabled={!editable}
                                value={form.data.site_name}
                                onChange={(e) => form.setData('site_name', e.target.value)}
                                error={form.errors.site_name}
                            />
                            <BrandColorField
                                value={form.data.brand_color}
                                disabled={!editable}
                                error={form.errors.brand_color}
                                onChange={(value) => form.setData('brand_color', value)}
                            />
                            {brandingMedia ? (
                                <div className="space-y-2">
                                    <Label>{t('Logo')}</Label>
                                    <div className="flex items-center gap-3">
                                        {previewURL ? (
                                            <img
                                                src={previewURL}
                                                alt=""
                                                className="h-12 w-12 rounded-lg border border-zinc-200 object-contain dark:border-zinc-800"
                                            />
                                        ) : (
                                            <div className="flex h-12 w-12 items-center justify-center rounded-lg border border-dashed border-zinc-300 text-xs text-zinc-400 dark:border-zinc-700">
                                                —
                                            </div>
                                        )}
                                        {editable ? (
                                            <div className="flex flex-wrap gap-2">
                                                <Button
                                                    type="button"
                                                    variant="outline"
                                                    size="sm"
                                                    disabled={uploading || form.processing}
                                                    onClick={() => setPickerOpen(true)}
                                                >
                                                    {t('From library')}
                                                </Button>
                                                <Button
                                                    type="button"
                                                    variant="outline"
                                                    size="sm"
                                                    disabled={uploading || form.processing}
                                                    onClick={() => fileInput.current?.click()}
                                                >
                                                    {uploading ? t('Uploading...') : t('Upload')}
                                                </Button>
                                                {form.data.logo_media_id ? (
                                                    <Button
                                                        type="button"
                                                        variant="ghost"
                                                        size="sm"
                                                        disabled={uploading || form.processing}
                                                        onClick={() => setLogo(null, '')}
                                                    >
                                                        {t('Remove')}
                                                    </Button>
                                                ) : null}
                                            </div>
                                        ) : null}
                                    </div>
                                    <p className="text-sm text-zinc-500 dark:text-zinc-400">
                                        {t('Square crop; public image for login, sidebar, and watermarks.')}
                                    </p>
                                    <FieldError message={form.errors.logo_media_id} />
                                    <input
                                        ref={fileInput}
                                        type="file"
                                        accept="image/*"
                                        className="hidden"
                                        onChange={(event) => onPickFile(event.target.files)}
                                    />
                                </div>
                            ) : null}
                        </CardContent>
                    </Card>

                    <Card id="settings-workspace">
                        <CardHeader>
                            <CardTitle>{workspaceLabel}</CardTitle>
                        </CardHeader>
                        <CardContent className="max-w-xl space-y-4">
                            <TextField
                                id="support_email"
                                label={t('Support email')}
                                type="email"
                                disabled={!editable}
                                value={form.data.support_email}
                                onChange={(e) => form.setData('support_email', e.target.value)}
                                error={form.errors.support_email}
                            />
                            <SelectField
                                id="default_timezone"
                                label={t('Default timezone')}
                                disabled={!editable}
                                value={form.data.default_timezone}
                                onChange={(value) => form.setData('default_timezone', coerceTimezone(value))}
                                error={form.errors.default_timezone}
                                options={[...timezoneSelectOptions]}
                            />
                            <SelectField
                                id="default_locale"
                                label={t('Default language')}
                                hint={t(
                                    'Used for group chat alerts, and for email to people who have not signed in yet.',
                                )}
                                disabled={!editable}
                                value={form.data.default_locale}
                                onChange={(value) => form.setData('default_locale', value)}
                                error={form.errors.default_locale}
                                options={localeOptions.map((option) => ({ value: option.id, label: option.label }))}
                            />
                            {brandingMedia ? (
                                <>
                                    <TextareaField
                                        id="site_description"
                                        label={t('Site description')}
                                        hint={t('Shown in search results and link previews.')}
                                        rows={3}
                                        maxLength={250}
                                        disabled={!editable}
                                        value={form.data.site_description}
                                        onChange={(e) => form.setData('site_description', e.target.value)}
                                        error={form.errors.site_description}
                                    />
                                    <TextField
                                        id="privacy_url"
                                        type="url"
                                        label={t('Privacy policy URL')}
                                        hint={t(
                                            'Linked from every visitor page. App stores require one; an article works.',
                                        )}
                                        placeholder="https://"
                                        disabled={!editable}
                                        value={form.data.privacy_url}
                                        onChange={(e) => form.setData('privacy_url', e.target.value)}
                                        error={form.errors.privacy_url}
                                    />
                                    <SwitchField
                                        id="search_indexing"
                                        label={t('Let search engines list visitor pages')}
                                        description={t('Sign-in, payment and account pages are never listed.')}
                                        disabled={!editable}
                                        checked={form.data.search_indexing}
                                        onCheckedChange={(checked) => form.setData('search_indexing', checked)}
                                    />
                                </>
                            ) : null}
                        </CardContent>
                    </Card>

                    {editable ? (
                        <Button disabled={form.processing || uploading}>
                            {form.processing ? t('Saving...') : t('Save')}
                        </Button>
                    ) : null}
                </form>

                {brandingMedia ? (
                    <>
                        <MediaPicker open={pickerOpen} onOpenChange={setPickerOpen} onSelect={onPickLibrary} />
                        <ImageCropDialog
                            open={cropOpen}
                            imageSrc={cropSrc}
                            onOpenChange={(open) => {
                                setCropOpen(open);
                                if (!open && cropObjectURL.current) {
                                    URL.revokeObjectURL(cropObjectURL.current);
                                    cropObjectURL.current = null;
                                    setCropSrc(null);
                                }
                            }}
                            onCropped={(file) => void uploadCropped(file)}
                        />
                    </>
                ) : null}

                {watermarkEnabled ? (
                    <div id="settings-watermark">
                        <WatermarkForm
                            watermark={watermark}
                            editable={editable}
                            hasLogo={Boolean(form.data.logo_media_id)}
                            base={base}
                        />
                    </div>
                ) : null}

                <ModuleSections page="settings" sections={sections} />
            </div>
            <BackToTop
                onClick={() => {
                    setActiveJump(jumps[0]?.id ?? '');
                    window.history.replaceState(
                        window.history.state,
                        '',
                        window.location.pathname + window.location.search,
                    );
                }}
            />
        </Page>
    );
}

function WatermarkForm({
    watermark,
    editable,
    hasLogo,
    base,
}: {
    watermark: Watermark;
    editable: boolean;
    hasLogo: boolean;
    base: string;
}) {
    const t = useT();
    const form = useForm({ ...watermark, logo: watermark.logo && hasLogo });

    function submit(event: FormEvent) {
        event.preventDefault();
        if (!editable) return;
        form.put(`${base}/settings/watermark`, { preserveScroll: true, onSuccess: () => form.setDefaults() });
    }

    return (
        <form className="mt-6 space-y-6" onSubmit={submit}>
            <Card>
                <CardHeader>
                    <CardTitle>{t('Image watermark')}</CardTitle>
                </CardHeader>
                <CardContent className="max-w-xl space-y-4">
                    <p className="text-sm text-zinc-500 dark:text-zinc-400">
                        {t('Used where a record asks for watermarked images, such as an article.')}
                    </p>
                    <TextField
                        id="watermark_text"
                        label={t('Watermark text')}
                        hint={t('Leave empty to use the site name.')}
                        maxLength={60}
                        disabled={!editable}
                        value={form.data.text}
                        onChange={(e) => form.setData('text', e.target.value)}
                        error={form.errors.text}
                    />
                    <SelectField
                        id="watermark_position"
                        label={t('Position')}
                        disabled={!editable}
                        value={form.data.position}
                        onChange={(value) => form.setData('position', value as Watermark['position'])}
                        error={form.errors.position}
                        options={[
                            { value: 'bottom-right', label: t('Bottom right') },
                            { value: 'tiled', label: t('Tiled') },
                        ]}
                    />
                    <TextField
                        id="watermark_opacity"
                        label={t('Opacity (%)')}
                        type="number"
                        min={10}
                        max={90}
                        disabled={!editable}
                        value={String(form.data.opacity)}
                        onChange={(e) => form.setData('opacity', Number(e.target.value))}
                        error={form.errors.opacity}
                    />
                    <SwitchField
                        id="watermark_logo"
                        label={t('Also stamp with workspace logo')}
                        description={
                            hasLogo
                                ? t('Uses the public logo from Branding.')
                                : t('Set a workspace logo under Branding first.')
                        }
                        disabled={!editable || !hasLogo}
                        checked={form.data.logo && hasLogo}
                        onCheckedChange={(checked) => form.setData('logo', checked)}
                    />
                    <SwitchField
                        id="watermark_viewer"
                        label={t('Stamp private images with the viewer')}
                        description={t("Every view of a private image carries the viewer's name, email and time.")}
                        disabled={!editable}
                        checked={form.data.viewer}
                        onCheckedChange={(checked) => form.setData('viewer', checked)}
                    />
                </CardContent>
            </Card>
            {editable ? (
                <Button disabled={form.processing}>{form.processing ? t('Saving...') : t('Save')}</Button>
            ) : null}
        </form>
    );
}

function BrandColorField({
    value,
    disabled,
    error,
    onChange,
}: {
    value: string;
    disabled: boolean;
    error?: string;
    onChange: (value: string) => void;
}) {
    const t = useT();
    return (
        <div className="space-y-2">
            <Label id="brand_color_label">{t('Brand color')}</Label>
            <ColorSwatches aria-labelledby="brand_color_label" value={value} disabled={disabled} onChange={onChange} />
            <FieldError message={error} />
        </div>
    );
}
