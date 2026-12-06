package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gabriel-vasile/mimetype"
	"github.com/google/uuid"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/queryutil"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
)

type usagePayload struct {
	Type  string `json:"type"`
	Kind  string `json:"kind"`
	ID    int64  `json:"id"`
	Label string `json:"label"`
	Href  string `json:"href"`
}

type mediaPayload struct {
	MediaFile
	URL        string         `json:"url"`
	Ref        string         `json:"ref"`
	InUse      bool           `json:"in_use"`
	UsageCount int            `json:"usage_count"`
	Usages     []usagePayload `json:"usages"`
	// ThumbURL is a small copy for previews; empty when the file has none.
	ThumbURL string           `json:"thumb_url,omitempty"`
	Variants []variantPayload `json:"variants,omitzero"`
	// Existing marks an upload answered with the identical file already stored.
	Existing bool `json:"existing,omitempty"`
}

type variantPayload struct {
	Kind      string    `json:"kind"`
	URL       string    `json:"url"`
	CreatedAt time.Time `json:"created_at"`
}

// usagePreviewLimit caps related rows loaded for list cells; UsageCount is the full total.
const usagePreviewLimit = 8

func present(r *web.Request, file MediaFile) mediaPayload {
	return presentFor(r, file, false)
}

// presentAPI points a private file's links at the token-authorized API routes.
func presentAPI(r *web.Request, file MediaFile) mediaPayload {
	return presentFor(r, file, true)
}

func presentFor(r *web.Request, file MediaFile, api bool) mediaPayload {
	usages := make([]usagePayload, 0, len(file.Usages))
	for _, usage := range file.Usages {
		usages = append(usages, presentUsage(usage))
	}
	if file.Source == "" {
		file.Source = SourceLibrary
	}
	count := len(usages)
	if file.UsagesCount != nil {
		count = *file.UsagesCount
	}
	var variants []variantPayload
	thumbURL := ""
	for _, variant := range file.Variants {
		if variant.Kind == VariantThumb {
			thumbURL = thumbLink(r, file, variant, api)
			continue
		}
		variants = append(variants, variantPayload{
			Kind:      variant.Kind,
			URL:       tenancy.PublicURL(r, variant.Path),
			CreatedAt: variant.CreatedAt,
		})
	}
	return mediaPayload{
		MediaFile:  file,
		URL:        fileURL(r, file, api),
		Ref:        Ref(file.ID),
		InUse:      count > 0,
		UsageCount: count,
		Usages:     usages,
		ThumbURL:   thumbURL,
		Variants:   variants,
	}
}

// thumbLink is a thumbnail's public URL, or for a private file its route.
func thumbLink(ctx context.Context, file MediaFile, thumb MediaVariant, api bool) string {
	if !file.Private() {
		return tenancy.PublicURL(ctx, thumb.Path)
	}
	return strings.TrimSuffix(fileURL(ctx, file, api), "/file") + "/thumb"
}

func presentUsage(usage MediaUsage) usagePayload {
	kind, href := usage.UsableType, ""
	if usable, ok := findUsable(usage.UsableType); ok {
		kind = usable.Label
		if usable.Href != nil {
			href = usable.Href(usage.UsableID)
		}
	}
	return usagePayload{
		Type:  usage.UsableType,
		Kind:  kind,
		ID:    usage.UsableID,
		Label: usage.Label,
		Href:  href,
	}
}

type IndexQuery struct {
	Trash  bool   `json:"trash"`
	Q      string `json:"q"`
	Kind   string `json:"kind"`
	Source string `json:"source"`
	Used   string `json:"used"`
}

func (q *IndexQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Q, rule.Max(500)),
		rule.Field(&q.Kind, rule.In("", "image", "other")),
		rule.Field(&q.Source, rule.In(sources()...)),
		rule.Field(&q.Used, rule.In("", "1", "0")),
	)
}

const mediaPageSize = 24

func Index(r *web.Request) *web.Response {
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	query, err := listMedia(r, q)
	if err != nil {
		return web.Fail(err)
	}
	page, err := query.CursorPaginate(r, r.Page(mediaPageSize))
	if err != nil {
		return web.Fail(err)
	}
	files := page.WithQueryString().Map(func(file MediaFile) mediaPayload { return present(r, file) })
	if r.ExpectsJSON() {
		return web.JSON(files)
	}
	usage, err := currentUsage(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/media/Index", inertia.Props{
		"storage":    usage,
		"trash_days": TrashDays,
		"files":      files,
		"trash":      q.Trash,
		"q":          strings.TrimSpace(q.Q),
		"kind":       q.Kind,
		"source":     q.Source,
		"used":       q.Used,
		"sources":    sourceOptions(),
	})
}

type sourceOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// sourceOptions lists the registered editors for the media library's source filter.
func sourceOptions() []sourceOption {
	options := make([]sourceOption, len(usables))
	for i, u := range usables {
		options[i] = sourceOption{Value: u.Type, Label: u.SourceLabel}
	}
	return options
}

// listMedia builds the shared media index query: newest-first, filterable, and
// safe for large libraries (cursor pages + prefix name search + EXISTS usage
// checks). A search that is a file URL finds that file, or for the URL of a
// watermarked copy the original it was made from.
func listMedia(r *web.Request, q IndexQuery) (*model.Builder[MediaFile], error) {
	scope := softdelete.Alive[MediaFile]
	if q.Trash {
		scope = softdelete.OnlyTrashed[MediaFile]
	}
	query := model.Query[MediaFile]().Scope(scope).
		With("user").
		WithCount("usages").
		WithQuery("usages", func(u *model.Builder[MediaUsage]) *model.Builder[MediaUsage] {
			return u.OrderByDesc("id").Limit(usagePreviewLimit)
		}).
		With("variants").
		OrderByDesc("id")
	if term := strings.TrimSpace(q.Q); strings.Contains(term, "/") {
		ids, err := fileIDsForURLs(r, []string{term})
		if err != nil {
			return nil, err
		}
		query = query.WhereIn("id", append(ids, 0))
	} else if term != "" {
		// Prefix match so the name index can be used at library scale.
		query = query.WhereLike("name", queryutil.EscapeLike(term)+"%", false)
	}
	switch q.Kind {
	case "image":
		query = query.WhereLike("mime", "image/%", false)
	case "other":
		query = query.WhereNotLike("mime", "image/%", false)
	}
	switch q.Source {
	case "":
	case SourceLibrary:
		if types := usableTypes(); len(types) > 0 {
			query = query.WhereNotIn("source", types)
		}
	default:
		query = query.Where("source", "=", q.Source)
	}
	switch q.Used {
	case "1":
		query = query.Has("usages")
	case "0":
		query = query.DoesntHave("usages")
	}
	return query, nil
}

// allowedTypes is what the media library accepts, matched on the detected file
// contents rather than the client's filename. Formats a browser runs as a page
// (HTML, SVG, XML) stay out, so a stored file can't script the app's origin.
var allowedTypes = []string{
	"jpg", "png", "gif", "webp", "bmp", "avif", "ico", "pdf", "txt", "csv", "json",
	"doc", "docx", "xls", "xlsx", "ppt", "pptx", "odt", "ods", "odp",
	"zip", "7z", "gz", "tar", "rar",
	"mp3", "wav", "ogg", "m4a", "flac", "mp4", "webm", "mov", "avi", "mkv",
}

const (
	maxUploadBytes = 200 << 20
	maxChunkKB     = 1024
	maxChunks      = maxUploadBytes / (512 << 10)
)

type StoreForm struct {
	File       *web.Upload `json:"file"`
	Source     string      `json:"source"`
	Visibility string      `json:"visibility"`
}

func (f *StoreForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.File, rule.Required, rule.File, rule.Max(maxUploadBytes>>10), rule.Mimes(allowedTypes...)),
		rule.Field(&f.Source, rule.Max(32), rule.In(sources()...)),
		rule.Field(&f.Visibility, rule.In("", VisibilityPublic, VisibilityPrivate)),
	)
}

func Store(r *web.Request) *web.Response {
	file, stored, failed := storeUpload(r)
	if failed != nil {
		return failed
	}
	if r.ExpectsJSON() {
		payload := present(r, file)
		if !stored {
			payload.Existing = true
			return web.JSON(payload)
		}
		return web.Created(payload)
	}
	if !stored {
		inertia.Flash(r, "status", "This file is already in the library.")
		return web.RedirectRoute("media.index")
	}
	inertia.Flash(r, "status", "File uploaded.")
	return web.RedirectRoute("media.index")
}

type ChunkForm struct {
	UploadID   string      `json:"upload_id"`
	Index      int         `json:"index"`
	Total      int         `json:"total"`
	Name       string      `json:"name"`
	Source     string      `json:"source"`
	Visibility string      `json:"visibility"`
	Chunk      *web.Upload `json:"chunk"`
}

func (f *ChunkForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.UploadID, rule.Required, rule.Max(64), rule.Regex(`^[A-Za-z0-9_-]+$`)),
		rule.Field(&f.Index, rule.Required, rule.Min(0), rule.Func(chunkIndexOK)),
		rule.Field(&f.Total, rule.Required, rule.Min(1), rule.Max(maxChunks)),
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Source, rule.Max(32), rule.In(sources()...)),
		rule.Field(&f.Visibility, rule.In("", VisibilityPublic, VisibilityPrivate)),
		rule.Field(&f.Chunk, rule.Required, rule.File, rule.Max(maxChunkKB)),
	)
}

func chunkIndexOK(_ context.Context, field validation.Field) error {
	total, okTotal := field.Other("total").Number()
	index, okIndex := field.Number()
	if okTotal && okIndex && int(index) >= int(total) {
		return field.Fail("The index must be less than total.")
	}
	return nil
}

func ChunkStore(r *web.Request) *web.Response {
	form, err := r.Validate[ChunkForm]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(401)
	}
	disk := tenancy.PrivateDisk(r)
	// Scope by user so another operator in the same tenant cannot append to
	// or finish someone else's upload_id.
	chunkRel := "media/chunks/" + strconv.FormatInt(user.ID, 10) + "/" + form.UploadID
	if err := writeChunk(r, disk, chunkRel+"/"+strconv.Itoa(form.Index)+".part", form.Chunk); err != nil {
		return web.Fail(err)
	}
	if form.Index == 0 {
		// Refuse a full library before the client sends every part.
		if err := ensureRoom(r, form.Chunk.Size); errors.Is(err, errStorageFull) {
			return web.Invalid("chunk", storageFullMessage)
		} else if err != nil {
			return web.Fail(err)
		}
		metaPath := tenancy.FilePath(r, chunkRel+"/meta.json")
		meta, _ := json.Marshal(map[string]string{
			"name":       form.Name,
			"source":     NormalizeSource(form.Source),
			"visibility": form.Visibility,
		})
		if err := disk.Put(r, metaPath, meta); err != nil {
			return web.Fail(err)
		}
	}
	// Keep the upload directory fresh so hourly prune skips in-flight uploads.
	active := tenancy.FilePath(r, chunkRel+"/.active")
	if err := disk.Put(r, active, []byte(time.Now().UTC().Format(time.RFC3339))); err != nil {
		return web.Fail(err)
	}

	for i := 0; i < form.Total; i++ {
		part := tenancy.FilePath(r, chunkRel+"/"+strconv.Itoa(i)+".part")
		exists, err := disk.Exists(r, part)
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			return web.JSON(map[string]any{"complete": false})
		}
	}

	name := form.Name
	opts := uploadOptions{
		Source:  form.Source,
		Private: form.Visibility == VisibilityPrivate,
	}
	metaPath := tenancy.FilePath(r, chunkRel+"/meta.json")
	if raw, err := disk.Get(r, metaPath); err == nil {
		var meta map[string]string
		if json.Unmarshal(raw, &meta) == nil {
			if meta["name"] != "" {
				name = meta["name"]
			}
			if meta["source"] != "" {
				opts.Source = meta["source"]
			}
			opts.Private = meta["visibility"] == VisibilityPrivate
		}
	}

	chunkDir := tenancy.FilePath(r, chunkRel)
	defer func() { _ = disk.DeleteDirectory(r, chunkDir) }()
	var assembled []byte
	for i := 0; i < form.Total; i++ {
		partPath := tenancy.FilePath(r, chunkRel+"/"+strconv.Itoa(i)+".part")
		part, err := disk.Get(r, partPath)
		if err != nil {
			return web.Fail(err)
		}
		if len(assembled)+len(part) > maxUploadBytes {
			return web.Invalid("chunk", "The file is too large.")
		}
		assembled = append(assembled, part...)
	}

	detected := mimetype.Detect(assembled)
	extension := strings.TrimPrefix(detected.Extension(), ".")
	if !slices.Contains(allowedTypes, extension) {
		return web.Invalid("chunk", "This file type is not allowed.")
	}
	mime, _, _ := strings.Cut(detected.String(), ";")
	uploadID := form.UploadID
	opts.UploadID = &uploadID
	file, stored, err := saveBytes(r, assembled, name, extension, mime, opts)
	if errors.Is(err, errStorageFull) {
		return web.Invalid("chunk", storageFullMessage)
	}
	if err != nil {
		return web.Fail(err)
	}
	payload := present(r, file)
	payload.Existing = !stored
	return web.JSON(map[string]any{"complete": true, "file": payload})
}

func Destroy(r *web.Request) *web.Response {
	file, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).FromRoute(r, "mediaFile")
	if err != nil {
		return web.Fail(err)
	}
	if count, err := usageCount(r, file.ID); err != nil {
		return web.Fail(err)
	} else if count > 0 {
		if r.ExpectsJSON() {
			return web.Invalid("file", "This file is still in use and can't be moved to trash.")
		}
		inertia.Flash(r, "error", "This file is still in use and can't be moved to trash.")
		return web.RedirectRoute("media.index")
	}
	if err := dropVariants(r, file.ID); err != nil {
		return web.Fail(err)
	}
	if !file.Private() {
		if err := quarantine(r, &file); err != nil {
			return web.Fail(err)
		}
	}
	if err := softdelete.Delete(r, &file); err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.NoContent()
	}
	inertia.Flash(r, "status", "File moved to trash.")
	return web.RedirectRoute("media.index")
}

// ShowFile serves a file through the app, so private files reach only users
// who may view media. When the tenant asks for it, a private image is stamped
// with the viewer; the browser may keep that copy for a few minutes so
// list thumbnails aren't redrawn on every visit. Public files redirect to
// their public URL, so one link works for any file.
func ShowFile(r *web.Request) *web.Response {
	file, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).FromRoute(r, "mediaFile")
	if err != nil {
		return web.Fail(err)
	}
	if !file.Private() {
		return web.Redirect(tenancy.PublicURL(r, file.Path))
	}

	if s, ok, err := viewerStamp(r); err != nil {
		return web.Fail(err)
	} else if ok && isImage(file.Mime) {
		data, err := tenancy.GetPrivate(r, file.Path)
		if err != nil {
			return web.Fail(err)
		}
		stamped, _, mime, err := watermark(data, s)
		switch {
		case err == nil:
			return web.Stream(func(w io.Writer) error {
				_, err := w.Write(stamped)
				return err
			}).WithHeader("Content-Type", mime).WithHeader("Cache-Control", privateFileCache)
		case !errors.Is(err, errUnsupportedImage):
			return web.Fail(err)
		}
	}
	return web.DiskFile(tenancy.PrivateDisk(r), file.Path).WithHeader("Cache-Control", privateFileCache)
}

const privateFileCache = "private, max-age=300"

const storageFullMessage = "Your plan's storage is full. Delete files or upgrade the plan."

// ShowThumb serves a file's thumbnail. A private file's thumbnail isn't
// stamped with the viewer: at this size there's nothing worth tracing.
// Without a thumbnail it serves the file, as ShowFile does.
func ShowThumb(r *web.Request) *web.Response {
	file, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).FromRoute(r, "mediaFile")
	if err != nil {
		return web.Fail(err)
	}
	thumb, err := model.Query[MediaVariant]().
		Where("media_file_id", "=", file.ID).
		Where("kind", "=", VariantThumb).
		First(r)
	if db.IsNotFound(err) {
		return ShowFile(r)
	}
	if err != nil {
		return web.Fail(err)
	}
	if !file.Private() {
		return web.Redirect(tenancy.PublicURL(r, thumb.Path))
	}
	return web.DiskFile(tenancy.PrivateDisk(r), thumb.Path).WithHeader("Cache-Control", privateFileCache)
}

// Restore brings back a soft-deleted media file.
func Restore(r *web.Request) *web.Response {
	file, err := model.Query[MediaFile]().Scope(softdelete.OnlyTrashed[MediaFile]).FromRoute(r, "mediaFile")
	if err != nil {
		return web.Fail(err)
	}
	if !file.Private() {
		if err := unquarantine(r, &file); err != nil {
			return web.Fail(err)
		}
	}
	if err := softdelete.Restore(r, &file); err != nil {
		return web.Fail(err)
	}
	if data, err := readFile(r, file); err == nil {
		addThumbnail(r, &file, data)
	}
	inertia.Flash(r, "status", "File restored.")
	return web.Redirect("/media?trash=1")
}

// ForceDestroy permanently removes a soft-deleted media file and its disk object.
func ForceDestroy(r *web.Request) *web.Response {
	file, err := model.Query[MediaFile]().Scope(softdelete.OnlyTrashed[MediaFile]).FromRoute(r, "mediaFile")
	if err != nil {
		return web.Fail(err)
	}
	purged, err := purge(r, file)
	if err != nil {
		return web.Fail(err)
	}
	if !purged {
		inertia.Flash(r, "error", "This file is still in use and can't be permanently deleted.")
		return web.Redirect("/media?trash=1")
	}
	inertia.Flash(r, "status", "File permanently deleted.")
	return web.Redirect("/media?trash=1")
}

// quarantine moves a public media object onto the private disk so the old
// public URL stops serving it while the row sits in trash.
func quarantine(r *web.Request, file *MediaFile) error {
	data, err := tenancy.GetPublic(r, file.Path)
	if err != nil {
		return err
	}
	trash := tenancy.FilePath(r, path.Join("media/trash", strconv.FormatInt(file.ID, 10), filepath.Base(file.Path)))
	if err := tenancy.PrivateDisk(r).Put(r, trash, data); err != nil {
		return err
	}
	if err := tenancy.DeletePublic(r, file.Path); err != nil {
		_ = tenancy.DeletePrivate(r, trash)
		return err
	}
	return model.Update(r, file, db.Values{"path": trash})
}

func unquarantine(r *web.Request, file *MediaFile) error {
	data, err := tenancy.GetPrivate(r, file.Path)
	if err != nil {
		return err
	}
	ext := strings.TrimPrefix(filepath.Ext(file.Path), ".")
	if ext == "" {
		ext = "bin"
	}
	stored := tenancy.FilePath(r, path.Join("media", uuid.New().String()+"."+ext))
	if err := tenancy.PublicDisk(r).Put(r, stored, data); err != nil {
		return err
	}
	trash := file.Path
	if err := model.Update(r, file, db.Values{"path": stored}); err != nil {
		_ = tenancy.DeletePublic(r, stored)
		return err
	}
	_ = tenancy.DeletePrivate(r, trash)
	return nil
}

func APIIndex(r *web.Request) *web.Response {
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	q.Trash = false
	query, err := listMedia(r, q)
	if err != nil {
		return web.Fail(err)
	}
	page, err := query.CursorPaginate(r, r.Page(mediaPageSize))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(page.WithQueryString().Map(func(file MediaFile) mediaPayload { return presentAPI(r, file) }))
}

// APIStore answers 201 for a new file, or 200 with the identical file the
// library already held.
func APIStore(r *web.Request) *web.Response {
	file, stored, failed := storeUpload(r)
	if failed != nil {
		return failed
	}
	payload := presentAPI(r, file)
	if !stored {
		payload.Existing = true
		return web.JSON(payload)
	}
	return web.Created(payload)
}

// storeUpload validates and saves a single-request upload for the web and API handlers.
func storeUpload(r *web.Request) (MediaFile, bool, *web.Response) {
	form, err := r.Validate[StoreForm]()
	if err != nil {
		return MediaFile{}, false, web.Fail(err)
	}
	file, stored, err := saveUpload(r, form.File, form.File.Name, uploadOptions{
		Source:  form.Source,
		Private: form.Visibility == VisibilityPrivate,
	})
	switch {
	case errors.Is(err, errDisallowedType):
		return file, false, web.Invalid("file", "This file type is not allowed.")
	case errors.Is(err, errStorageFull):
		return file, false, web.Invalid("file", storageFullMessage)
	case errors.Is(err, errTooLarge):
		return file, false, web.Invalid("file", "The file is too large.")
	case err != nil:
		return file, false, web.Fail(err)
	}
	return file, stored, nil
}

func APIDestroy(r *web.Request) *web.Response {
	return Destroy(r)
}

var (
	errDisallowedType = fmt.Errorf("disallowed media type")
	errTooLarge       = fmt.Errorf("media file too large")
)

// saveUpload reads the upload, detects its type from contents (not the client
// Content-Type), and stores it under a random name with the detected extension.
func saveUpload(r *web.Request, upload *web.Upload, name string, opts uploadOptions) (MediaFile, bool, error) {
	src, err := upload.Open()
	if err != nil {
		return MediaFile{}, false, err
	}
	defer src.Close()
	data, err := io.ReadAll(io.LimitReader(src, maxUploadBytes+1))
	if err != nil {
		return MediaFile{}, false, err
	}
	if len(data) > maxUploadBytes {
		return MediaFile{}, false, errTooLarge
	}
	detected := mimetype.Detect(data)
	extension := strings.TrimPrefix(detected.Extension(), ".")
	if !slices.Contains(allowedTypes, extension) {
		return MediaFile{}, false, errDisallowedType
	}
	mime, _, _ := strings.Cut(detected.String(), ";")
	return saveBytes(r, data, name, extension, mime, opts)
}

func authorID(r *web.Request) (int64, error) {
	if authz.IsService(r) {
		return authz.AuthorID(r)
	}
	user := models.CurrentUser(r)
	if user == nil || user.ID == 0 {
		return 0, fmt.Errorf("unauthenticated")
	}
	return user.ID, nil
}

func writeChunk(r *web.Request, disk *storage.Disk, rel string, upload *web.Upload) error {
	f, err := upload.Open()
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	return disk.Put(r, tenancy.FilePath(r, rel), data)
}
