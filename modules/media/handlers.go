package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/i18n"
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
	ThumbURL string `json:"thumb_url,omitempty"`
	// MediumURL is a screen-sized copy of a large image; empty when the file
	// is small enough to show as it is.
	MediumURL string           `json:"medium_url,omitempty"`
	Variants  []variantPayload `json:"variants,omitzero"`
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
		usages = append(usages, presentUsage(r, usage))
	}
	count := len(usages)
	if file.UsagesCount != nil {
		count = *file.UsagesCount
	}
	var variants []variantPayload
	thumbURL, mediumURL := "", ""
	for _, variant := range file.Variants {
		switch variant.Kind {
		case VariantThumb:
			thumbURL = sizeLink(r, file, variant, api)
			continue
		case VariantMedium:
			mediumURL = sizeLink(r, file, variant, api)
			continue
		case VariantShared:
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
		MediumURL:  mediumURL,
		Variants:   variants,
	}
}

// sizeLink is a scaled copy's public URL, or for a private file its route.
func sizeLink(ctx context.Context, file MediaFile, variant MediaVariant, api bool) string {
	if !file.Private() {
		return tenancy.PublicURL(ctx, variant.Path)
	}
	return strings.TrimSuffix(fileURL(ctx, file, api), "/file") + "/" + variant.Kind
}

func presentUsage(ctx context.Context, usage MediaUsage) usagePayload {
	kind, href := usage.UsableType, ""
	if usable, ok := findUsable(usage.UsableType); ok {
		kind = usable.Label
		if usable.Href != nil {
			href = tenancy.Path(ctx, usable.Href(usage.UsableID))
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
	// Folder is a folder id, "none" for files in no folder, or "" for all.
	Folder string `json:"folder"`
	// Mine keeps the current user's uploads.
	Mine bool `json:"mine"`
	// IDs keeps the listed files, such as those a body being edited refers to.
	IDs string `json:"ids"`
}

func (q *IndexQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Q, rule.Max(500)),
		rule.Field(&q.Kind, rule.In("", "image", "image_no_alt", "other")),
		rule.Field(&q.Source, rule.In(sources()...)),
		rule.Field(&q.Used, rule.In("", "1", "0")),
		rule.Field(&q.Folder, rule.Max(20), rule.Regex(`^(|none|[0-9]+)$`)),
		rule.Field(&q.IDs, rule.Max(2000), rule.Regex(`^[0-9]*(,[0-9]+)*$`)),
	)
}

const mediaPageSize = 24

// mediaCountCap is where the list stops counting: past it "10,000+" is all
// anyone needs to know about a filter.
const mediaCountCap = 10_000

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
	folders, err := listFolders(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/media/Index", inertia.Props{
		"folders":    folders,
		"folder":     q.Folder,
		"storage":    usage,
		"trash_days": TrashDays,
		"files":      files,
		"total": queryutil.CursorTotal(r, "media", func(ctx context.Context) (queryutil.Capped, error) {
			query, err := filterMedia(r, q)
			if err != nil {
				return queryutil.Capped{}, err
			}
			return queryutil.CountUpTo(ctx, query, mediaCountCap)
		}),
		"trash":     q.Trash,
		"q":         strings.TrimSpace(q.Q),
		"kind":      q.Kind,
		"source":    q.Source,
		"used":      q.Used,
		"sources":   sourceOptions(),
		"protected": Protected(r),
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
// safe for large libraries (cursor pages + prefix search + EXISTS usage
// checks); searchMedia says what a search term matches.
func listMedia(r *web.Request, q IndexQuery) (*model.Builder[MediaFile], error) {
	query, err := filterMedia(r, q)
	if err != nil {
		return nil, err
	}
	return query.
		With("user").
		WithCount("usages").
		WithWhere("usages", func(u *model.Builder[MediaUsage]) *model.Builder[MediaUsage] {
			return u.OrderByDesc("id").Limit(usagePreviewLimit)
		}).
		With("variants").
		OrderByDesc("id"), nil
}

// filterMedia is the files the list's filters keep, without what each row
// loads, so counting them reads nothing else.
func filterMedia(r *web.Request, q IndexQuery) (*model.Builder[MediaFile], error) {
	scope := softdelete.Alive[MediaFile]
	if q.Trash {
		scope = softdelete.OnlyTrashed[MediaFile]
	}
	query, err := searchMedia(r, model.Query[MediaFile]().Scope(scope), strings.TrimSpace(q.Q))
	if err != nil {
		return nil, err
	}
	if q.Mine {
		userID, err := authorID(r)
		if err != nil {
			return nil, err
		}
		query = query.Where("user_id", "=", userID)
	}
	if q.IDs != "" {
		var ids []int64
		for _, raw := range strings.Split(q.IDs, ",") {
			if id, err := strconv.ParseInt(raw, 10, 64); err == nil {
				ids = append(ids, id)
			}
		}
		query = query.WhereIn("id", append(ids, 0))
	}
	switch q.Kind {
	case "image":
		query = query.WhereLike("mime", "image/%", false)
	case "image_no_alt":
		query = query.WhereLike("mime", "image/%", false).Where("alt", "=", "")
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
	switch q.Folder {
	case "":
	case "none":
		query = query.WhereNull("folder_id")
	default:
		query = query.Where("folder_id", "=", q.Folder)
	}
	return query, nil
}

var idSearchPattern = regexp.MustCompile(`^(?:#|media:)(\d+)$`)

// searchMedia narrows query to what a search box term finds: "#12" or
// "media:12" is that file; a URL is the file it serves (a copy's URL finds
// its original); anything else matches the start of a file's name or alt
// text, or of the title of a record that uses it. Prefix matches keep the
// trigram indexes usable at library scale on Postgres.
func searchMedia(ctx context.Context, query *model.Builder[MediaFile], term string) (*model.Builder[MediaFile], error) {
	switch {
	case term == "":
		return query, nil
	case idSearchPattern.MatchString(term):
		return query.Where("id", "=", idSearchPattern.FindStringSubmatch(term)[1]), nil
	case strings.Contains(term, "/"):
		ids, err := fileIDsForURLs(ctx, []string{term})
		if err != nil {
			return nil, err
		}
		return query.WhereIn("id", append(ids, 0)), nil
	}
	prefix := queryutil.EscapeLike(term) + "%"
	switch db.From(ctx).Dialect() {
	case db.Postgres:
		// Matching usages as an array, worked out once, lets Postgres join
		// the three trigram indexes; as EXISTS it would test every file.
		return query.WhereGroup(func(q *model.Builder[MediaFile]) *model.Builder[MediaFile] {
			return q.WhereLike("name", prefix, false).
				OrWhereLike("alt", prefix, false).
				OrWhereRaw("id = any(array(select media_file_id from media_usages where label ilike ?))", prefix)
		}), nil
	case db.MySQL, db.MariaDB:
		// Their default collations already ignore case, so a plain like can
		// range-scan each index; the derived table makes them collect the
		// matches once instead of testing every file.
		return query.WhereRaw("id in (select id from ("+
			"select id from media_files where name like ? "+
			"union select id from media_files where alt like ? "+
			"union select media_file_id from media_usages where label like ?) matched)", prefix, prefix, prefix), nil
	}
	return query.WhereGroup(func(q *model.Builder[MediaFile]) *model.Builder[MediaFile] {
		return q.WhereLike("name", prefix, false).
			OrWhereLike("alt", prefix, false).
			OrHasWhere("usages", func(u *model.Builder[MediaUsage]) *model.Builder[MediaUsage] {
				return u.WhereLike("label", prefix, false)
			})
	}), nil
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

// ClientChunkBytes is the part size resources/js/lib/media-upload.ts sends
// (CHUNK_BYTES; tests/lint checks the two agree). maxChunks counts on it, so a
// smaller client part would refuse files near maxUploadBytes.
const ClientChunkBytes = 512 << 10

const (
	maxUploadBytes = 200 << 20
	maxChunkKB     = 1024
	maxChunks      = maxUploadBytes / ClientChunkBytes
)

type StoreForm struct {
	File       *web.Upload `json:"file"`
	Source     string      `json:"source"`
	Alt        string      `json:"alt"`
	Visibility string      `json:"visibility"`
	FolderID   *int64      `json:"folder_id"`
}

func (f *StoreForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.File, rule.Required, rule.File, rule.Max(maxUploadBytes>>10), rule.Mimes(allowedTypes...)),
		rule.Field(&f.Source, rule.Max(32), rule.In(sources()...)),
		rule.Field(&f.Alt, rule.Max(500)),
		rule.Field(&f.Visibility, rule.In("", VisibilityPublic, VisibilityPrivate), rule.Func(privateNeedsPlan)),
		rule.Field(&f.FolderID, model.Exists[MediaFolder]()),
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
		i18n.Flash(r, "status", "This file is already in the library.")
		return web.RedirectRoute("media.index")
	}
	i18n.Flash(r, "status", "File uploaded.")
	return web.RedirectRoute("media.index")
}

type ChunkForm struct {
	UploadID   string `json:"upload_id"`
	Index      int    `json:"index"`
	Total      int    `json:"total"`
	Name       string `json:"name"`
	Source     string `json:"source"`
	Alt        string `json:"alt"`
	Visibility string `json:"visibility"`
	FolderID   *int64 `json:"folder_id"`
	// Replaces is the id of a live file whose contents the upload replaces.
	Replaces *int64      `json:"replaces"`
	Chunk    *web.Upload `json:"chunk"`
}

func (f *ChunkForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.UploadID, rule.Required, rule.Max(64), rule.Regex(`^[A-Za-z0-9_-]+$`)),
		rule.Field(&f.Index, rule.Required, rule.Min(0), rule.Func(chunkIndexOK)),
		rule.Field(&f.Total, rule.Required, rule.Min(1), rule.Max(maxChunks)),
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Source, rule.Max(32), rule.In(sources()...)),
		rule.Field(&f.Alt, rule.Max(500)),
		rule.Field(&f.Visibility, rule.In("", VisibilityPublic, VisibilityPrivate), rule.Func(privateNeedsPlan)),
		rule.Field(&f.FolderID, model.Exists[MediaFolder]()),
		rule.Field(&f.Replaces, softdelete.Exists[MediaFile]()),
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
		// Refuse a full library before the client sends every part. A
		// replacement is checked once assembled, against the size it replaces.
		if form.Replaces == nil {
			if err := ensureRoom(r, form.Chunk.Size); errors.Is(err, errStorageFull) {
				return i18n.Invalid(r, "chunk", "Your plan's storage is full. Delete files or upgrade the plan.")
			} else if err != nil {
				return web.Fail(err)
			}
		}
		if err := saveChunkMeta(r, disk, chunkRel, metaOf(form)); err != nil {
			return web.Fail(err)
		}
	}
	if err := touchChunks(r, disk, chunkRel); err != nil {
		return web.Fail(err)
	}
	complete, err := chunksComplete(r, disk, chunkRel, form.Total)
	if err != nil {
		return web.Fail(err)
	}
	if !complete {
		return web.JSON(map[string]any{"complete": false})
	}
	release, claimed, err := claimChunks(r, chunkRel)
	if err != nil {
		return web.Fail(err)
	}
	if !claimed {
		// Another request holding the last part is joining them already.
		return web.Abort(http.StatusConflict)
	}
	defer release()

	meta := loadChunkMeta(r, disk, chunkRel, metaOf(form))
	chunkDir := tenancy.FilePath(r, chunkRel)
	defer func() { _ = disk.DeleteDirectory(r, chunkDir) }()
	joined, err := joinChunks(r, disk, chunkRel, form.Total)
	if errors.Is(err, errTooLarge) {
		return i18n.Invalid(r, "chunk", "The file is too large.")
	}
	if err != nil {
		return web.Fail(err)
	}
	defer removeTemp(joined)
	extension, mime, err := detectType(joined)
	if errors.Is(err, errDisallowedType) {
		return i18n.Invalid(r, "chunk", "This file type is not allowed.")
	}
	if err != nil {
		return web.Fail(err)
	}

	if meta.Replaces != nil {
		file, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).Where("id", "=", *meta.Replaces).First(r)
		if err != nil {
			return web.Fail(err)
		}
		if failed := replaceFailed(r, "chunk", replaceFile(r, &file, joined, extension, mime)); failed != nil {
			return failed
		}
		return web.JSON(map[string]any{"complete": true, "file": present(r, file)})
	}
	uploadID := form.UploadID
	file, stored, err := saveContents(r, joined, meta.Name, extension, mime, uploadOptions{
		Source:   meta.Source,
		Alt:      meta.Alt,
		Private:  meta.Visibility == VisibilityPrivate,
		FolderID: meta.FolderID,
		UploadID: &uploadID,
	})
	if errors.Is(err, errStorageFull) {
		return i18n.Invalid(r, "chunk", "Your plan's storage is full. Delete files or upgrade the plan.")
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
	if err := trashFile(r, &file); errors.Is(err, errInUse) {
		if r.ExpectsJSON() {
			return i18n.Invalid(r, "file", "This file is still in use and can't be moved to trash.")
		}
		i18n.Flash(r, "error", "This file is still in use and can't be moved to trash.")
		return web.RedirectRoute("media.index")
	} else if err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.NoContent()
	}
	i18n.Flash(r, "status", "File moved to trash.")
	return web.RedirectRoute("media.index")
}

// ShowFile serves a file through the app, so private files reach only users
// who may view media. When the tenant asks for it, a private image is stamped
// with the viewer; the browser may keep that copy for a few minutes so
// list thumbnails aren't redrawn on every visit. Public files redirect to
// their public URL, so one link works for any file, except the PDFs and text
// the console previews, which stay on the app's origin so a frame or fetch
// can load them.
func ShowFile(r *web.Request) *web.Response {
	file, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).FromRoute(r, "mediaFile")
	if err != nil {
		return web.Fail(err)
	}
	if previewable(file.Mime) {
		disk := tenancy.PrivateDisk(r)
		if !file.Private() {
			disk = tenancy.PublicDisk(r)
		}
		return inlineFile(disk, file.Path, file.Mime).WithHeader("Cache-Control", privateFileCache)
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

const pdfMime = "application/pdf"

// previewable reports whether the console shows a file of this type in place:
// PDFs in the browser's viewer, text read as it is.
func previewable(mime string) bool {
	switch mime {
	case pdfMime, "text/plain", "text/csv", "application/json":
		return true
	}
	return false
}

// inlineFile serves path as mime. A PDF drops the sandbox the framework puts
// on disk files: browsers refuse to run their PDF viewer in a sandboxed
// document. That is safe because mime was detected from the file's bytes, so
// nothing served as a PDF can render as a page.
func inlineFile(disk *storage.Disk, path, mime string) *web.Response {
	res := web.DiskFile(disk, path).WithHeader("Content-Type", mime)
	if mime != pdfMime {
		return res
	}
	return res.Then(func(_ *web.Request, res *web.Response) error {
		res.Header.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'self'")
		return nil
	})
}

// ShowThumb serves a file's thumbnail. A private file's thumbnail isn't
// stamped with the viewer: at this size there's nothing worth tracing.
func ShowThumb(r *web.Request) *web.Response {
	return showSize(r, VariantThumb)
}

// ShowMedium serves a file's screen-sized copy, stamped like the file itself.
func ShowMedium(r *web.Request) *web.Response {
	return showSize(r, VariantMedium)
}

// showSize serves one of a file's scaled copies, or the file itself (as
// ShowFile does) when it has none.
func showSize(r *web.Request, kind string) *web.Response {
	file, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).FromRoute(r, "mediaFile")
	if err != nil {
		return web.Fail(err)
	}
	variant, err := model.Query[MediaVariant]().
		Where("media_file_id", "=", file.ID).
		Where("kind", "=", kind).
		First(r)
	if db.IsNotFound(err) {
		return ShowFile(r)
	}
	if err != nil {
		return web.Fail(err)
	}
	if !file.Private() {
		return web.Redirect(tenancy.PublicURL(r, variant.Path))
	}
	if kind != VariantThumb {
		if s, ok, err := viewerStamp(r); err != nil {
			return web.Fail(err)
		} else if ok {
			data, err := tenancy.GetPrivate(r, variant.Path)
			if err != nil {
				return web.Fail(err)
			}
			stamped, _, mime, err := watermark(data, s)
			if err != nil {
				return web.Fail(err)
			}
			return web.Stream(func(w io.Writer) error {
				_, err := w.Write(stamped)
				return err
			}).WithHeader("Content-Type", mime).WithHeader("Cache-Control", privateFileCache)
		}
	}
	return web.DiskFile(tenancy.PrivateDisk(r), variant.Path).WithHeader("Cache-Control", privateFileCache)
}

// Restore brings back a soft-deleted media file.
func Restore(r *web.Request) *web.Response {
	file, err := model.Query[MediaFile]().Scope(softdelete.OnlyTrashed[MediaFile]).FromRoute(r, "mediaFile")
	if err != nil {
		return web.Fail(err)
	}
	if err := restoreFile(r, &file); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "File restored.")
	return web.Redirect(tenancy.Path(r, "/media?trash=1"))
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
		i18n.Flash(r, "error", "This file is still in use and can't be permanently deleted.")
		return web.Redirect(tenancy.Path(r, "/media?trash=1"))
	}
	i18n.Flash(r, "status", "File permanently deleted.")
	return web.Redirect(tenancy.Path(r, "/media?trash=1"))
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
		Source:   form.Source,
		Alt:      form.Alt,
		Private:  form.Visibility == VisibilityPrivate,
		FolderID: form.FolderID,
	})
	switch {
	case errors.Is(err, errDisallowedType):
		return file, false, i18n.Invalid(r, "file", "This file type is not allowed.")
	case errors.Is(err, errStorageFull):
		return file, false, i18n.Invalid(r, "file", "Your plan's storage is full. Delete files or upgrade the plan.")
	case errors.Is(err, errTooLarge):
		return file, false, i18n.Invalid(r, "file", "The file is too large.")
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

// saveUpload detects the upload's type from its contents (not the client
// Content-Type) and stores it under a random name with the detected extension.
func saveUpload(r *web.Request, upload *web.Upload, name string, opts uploadOptions) (MediaFile, bool, error) {
	src, extension, mime, err := openUpload(upload)
	if err != nil {
		return MediaFile{}, false, err
	}
	defer src.Close()
	return saveContents(r, src, name, extension, mime, opts)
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

// UpdateForm changes any of a file's details; fields left out keep theirs.
type UpdateForm struct {
	Name       validation.Sometimes[string] `json:"name"`
	Alt        validation.Sometimes[string] `json:"alt"`
	FolderID   validation.Sometimes[*int64] `json:"folder_id"`
	Visibility validation.Sometimes[string] `json:"visibility"`
}

func (f *UpdateForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Alt, rule.Max(500)),
		rule.Field(&f.FolderID, model.Exists[MediaFolder]()),
		rule.Field(&f.Visibility, rule.Required, rule.In(VisibilityPublic, VisibilityPrivate)),
	)
}

func Update(r *web.Request) *web.Response {
	if _, failed := applyUpdate(r); failed != nil {
		return failed
	}
	i18n.Flash(r, "status", "File updated.")
	return web.Back()
}

func APIUpdate(r *web.Request) *web.Response {
	file, failed := applyUpdate(r)
	if failed != nil {
		return failed
	}
	if err := model.Load(r, &file, "variants"); err != nil {
		return web.Fail(err)
	}
	return web.JSON(presentAPI(r, file))
}

func applyUpdate(r *web.Request) (MediaFile, *web.Response) {
	file, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).FromRoute(r, "mediaFile")
	if err != nil {
		return file, web.Fail(err)
	}
	form, err := r.Validate[UpdateForm]()
	if err != nil {
		return file, web.Fail(err)
	}
	// A file that is already private may keep that without the plan.
	if v, ok := form.Visibility.Get(); ok && v == VisibilityPrivate && !file.Private() && !Protected(r) {
		return file, i18n.Invalid(r, "visibility", "Private files need a plan with media protection.")
	}
	if err := updateFile(r, &file, form); errors.Is(err, errInUse) {
		return file, i18n.Invalid(r, "visibility", "This file is in use, so it can't be made private.")
	} else if err != nil {
		return file, web.Fail(err)
	}
	return file, nil
}

func updateFile(ctx context.Context, file *MediaFile, form UpdateForm) error {
	if visibility, ok := form.Visibility.Get(); ok {
		if err := changeVisibility(ctx, file, visibility); err != nil {
			return err
		}
	}
	if !form.Name.Present && !form.Alt.Present && !form.FolderID.Present {
		return nil
	}
	return model.Update(ctx, file, db.Values{"name": form.Name, "alt": form.Alt, "folder_id": form.FolderID})
}
