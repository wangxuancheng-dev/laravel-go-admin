package media

import (
	"context"
	"encoding/json"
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
}

// usagePreviewLimit caps related rows loaded for list cells; UsageCount is the full total.
const usagePreviewLimit = 8

func present(r *web.Request, file MediaFile) mediaPayload {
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
	return mediaPayload{
		MediaFile:  file,
		URL:        tenancy.PublicURL(r, file.Path),
		Ref:        Ref(file.ID),
		InUse:      count > 0,
		UsageCount: count,
		Usages:     usages,
	}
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
		rule.Field(&q.Q, rule.Max(100)),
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
	page, err := listMedia(r, q).CursorPaginate(r, r.Page(mediaPageSize))
	if err != nil {
		return web.Fail(err)
	}
	files := page.WithQueryString().Map(func(file MediaFile) mediaPayload { return present(r, file) })
	if r.ExpectsJSON() {
		return web.JSON(files)
	}
	return inertia.Render("admin/media/Index", inertia.Props{
		"files":   files,
		"trash":   q.Trash,
		"q":       strings.TrimSpace(q.Q),
		"kind":    q.Kind,
		"source":  q.Source,
		"used":    q.Used,
		"sources": sourceOptions(),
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
// safe for large libraries (cursor pages + prefix name search + EXISTS usage checks).
func listMedia(r *web.Request, q IndexQuery) *model.Builder[MediaFile] {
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
		OrderByDesc("id")
	if term := strings.TrimSpace(q.Q); term != "" {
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
	return query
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
	File   *web.Upload `json:"file"`
	Source string      `json:"source"`
}

func (f *StoreForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.File, rule.Required, rule.File, rule.Max(maxUploadBytes>>10), rule.Mimes(allowedTypes...)),
		rule.Field(&f.Source, rule.Max(32), rule.In(sources()...)),
	)
}

func Store(r *web.Request) *web.Response {
	file, failed := storeUpload(r)
	if failed != nil {
		return failed
	}
	if r.ExpectsJSON() {
		return web.Created(present(r, file))
	}
	inertia.Flash(r, "status", "File uploaded.")
	return web.RedirectRoute("media.index")
}

type ChunkForm struct {
	UploadID string      `json:"upload_id"`
	Index    int         `json:"index"`
	Total    int         `json:"total"`
	Name     string      `json:"name"`
	Source   string      `json:"source"`
	Chunk    *web.Upload `json:"chunk"`
}

func (f *ChunkForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.UploadID, rule.Required, rule.Max(64), rule.Regex(`^[A-Za-z0-9_-]+$`)),
		rule.Field(&f.Index, rule.Required, rule.Min(0), rule.Func(chunkIndexOK)),
		rule.Field(&f.Total, rule.Required, rule.Min(1), rule.Max(maxChunks)),
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Source, rule.Max(32), rule.In(sources()...)),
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
		metaPath := tenancy.FilePath(r, chunkRel+"/meta.json")
		meta, _ := json.Marshal(map[string]string{
			"name":   form.Name,
			"source": NormalizeSource(form.Source),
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
	source := NormalizeSource(form.Source)
	metaPath := tenancy.FilePath(r, chunkRel+"/meta.json")
	if raw, err := disk.Get(r, metaPath); err == nil {
		var meta map[string]string
		if json.Unmarshal(raw, &meta) == nil {
			if meta["name"] != "" {
				name = meta["name"]
			}
			if meta["source"] != "" {
				source = NormalizeSource(meta["source"])
			}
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
	file, err := saveBytes(r, assembled, name, extension, mime, &uploadID, source)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"complete": true, "file": present(r, file)})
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
	if err := quarantine(r, &file); err != nil {
		return web.Fail(err)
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

// Restore brings back a soft-deleted media file.
func Restore(r *web.Request) *web.Response {
	file, err := model.Query[MediaFile]().Scope(softdelete.OnlyTrashed[MediaFile]).FromRoute(r, "mediaFile")
	if err != nil {
		return web.Fail(err)
	}
	if err := unquarantine(r, &file); err != nil {
		return web.Fail(err)
	}
	if err := softdelete.Restore(r, &file); err != nil {
		return web.Fail(err)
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
	if count, err := usageCount(r, file.ID); err != nil {
		return web.Fail(err)
	} else if count > 0 {
		inertia.Flash(r, "error", "This file is still in use and can't be permanently deleted.")
		return web.Redirect("/media?trash=1")
	}
	_ = tenancy.DeletePrivate(r, file.Path)
	_ = tenancy.DeletePublic(r, file.Path)
	if err := softdelete.ForceDelete(r, &file); err != nil {
		return web.Fail(err)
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
	fromPrivate := err == nil
	if err != nil {
		// Rows trashed before quarantine still live on the public disk.
		data, err = tenancy.GetPublic(r, file.Path)
		if err != nil {
			return err
		}
	}
	ext := strings.TrimPrefix(filepath.Ext(file.Path), ".")
	if ext == "" {
		ext = "bin"
	}
	stored := tenancy.FilePath(r, path.Join("media", uuid.New().String()+"."+ext))
	if err := tenancy.PublicDisk(r).Put(r, stored, data); err != nil {
		return err
	}
	old := file.Path
	if err := model.Update(r, file, db.Values{"path": stored}); err != nil {
		_ = tenancy.DeletePublic(r, stored)
		return err
	}
	if fromPrivate {
		_ = tenancy.DeletePrivate(r, old)
	} else if old != stored {
		_ = tenancy.DeletePublic(r, old)
	}
	return nil
}

func APIIndex(r *web.Request) *web.Response {
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	q.Trash = false
	page, err := listMedia(r, q).CursorPaginate(r, r.Page(mediaPageSize))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(page.WithQueryString().Map(func(file MediaFile) mediaPayload { return present(r, file) }))
}

func APIStore(r *web.Request) *web.Response {
	file, failed := storeUpload(r)
	if failed != nil {
		return failed
	}
	return web.Created(present(r, file))
}

// storeUpload validates and saves a single-request upload for the web and API handlers.
func storeUpload(r *web.Request) (MediaFile, *web.Response) {
	form, err := r.Validate[StoreForm]()
	if err != nil {
		return MediaFile{}, web.Fail(err)
	}
	file, err := saveUpload(r, form.File, form.File.Name, nil, NormalizeSource(form.Source))
	if err == errDisallowedType {
		return file, web.Invalid("file", "This file type is not allowed.")
	}
	if err == errTooLarge {
		return file, web.Invalid("file", "The file is too large.")
	}
	if err != nil {
		return file, web.Fail(err)
	}
	return file, nil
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
func saveUpload(r *web.Request, upload *web.Upload, name string, uploadID *string, source string) (MediaFile, error) {
	src, err := upload.Open()
	if err != nil {
		return MediaFile{}, err
	}
	defer src.Close()
	data, err := io.ReadAll(io.LimitReader(src, maxUploadBytes+1))
	if err != nil {
		return MediaFile{}, err
	}
	if len(data) > maxUploadBytes {
		return MediaFile{}, errTooLarge
	}
	detected := mimetype.Detect(data)
	extension := strings.TrimPrefix(detected.Extension(), ".")
	if !slices.Contains(allowedTypes, extension) {
		return MediaFile{}, errDisallowedType
	}
	mime, _, _ := strings.Cut(detected.String(), ";")
	return saveBytes(r, data, name, extension, mime, uploadID, source)
}

// saveBytes stores data under a random name with the detected extension, so
// the client's filename never decides how the file is served.
func saveBytes(r *web.Request, data []byte, name, extension, mime string, uploadID *string, source string) (MediaFile, error) {
	disk := tenancy.PublicDisk(r)
	stored := tenancy.FilePath(r, path.Join("media", uuid.New().String()+"."+extension))
	if err := disk.Put(r, stored, data); err != nil {
		return MediaFile{}, err
	}
	return createRecord(r, stored, name, mime, int64(len(data)), uploadID, source)
}

func createRecord(r *web.Request, storedPath, name, mime string, size int64, uploadID *string, source string) (MediaFile, error) {
	userID, err := authorID(r)
	if err != nil {
		return MediaFile{}, err
	}
	if mime == "" {
		mime = "application/octet-stream"
	}
	file := MediaFile{
		UserID:   userID,
		Name:     filepath.Base(name),
		Path:     storedPath,
		Mime:     mime,
		Size:     size,
		Source:   NormalizeSource(source),
		UploadID: uploadID,
	}
	if err := model.Create(r, &file); err != nil {
		_ = tenancy.DeletePublic(r, storedPath)
		return MediaFile{}, err
	}
	return file, nil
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
