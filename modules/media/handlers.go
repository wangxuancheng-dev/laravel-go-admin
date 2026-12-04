package media

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/google/uuid"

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

type mediaPayload struct {
	MediaFile
	URL string `json:"url"`
}

func present(r *web.Request, file MediaFile) mediaPayload {
	return mediaPayload{MediaFile: file, URL: tenancy.PublicURL(r, file.Path)}
}

type IndexQuery struct {
	Trash bool   `json:"trash"`
	Q     string `json:"q"`
	Kind  string `json:"kind"`
}

func (q *IndexQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Q, rule.Max(100)),
		rule.Field(&q.Kind, rule.In("", "image", "other")),
	)
}

func Index(r *web.Request) *web.Response {
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	scope := softdelete.Alive[MediaFile]
	if q.Trash {
		scope = softdelete.OnlyTrashed[MediaFile]
	}
	query := model.Query[MediaFile]().Scope(scope).With("user")
	if term := strings.TrimSpace(q.Q); term != "" {
		pattern := "%" + queryutil.EscapeLike(term) + "%"
		query = query.WhereLike("name", pattern, false)
	}
	switch q.Kind {
	case "image":
		query = query.WhereLike("mime", "image/%", false)
	case "other":
		query = query.WhereNotLike("mime", "image/%", false)
	}
	page, err := query.OrderByDesc("id").Paginate(r, r.Page(15))
	if err != nil {
		return web.Fail(err)
	}
	files := page.WithQueryString().Map(func(file MediaFile) mediaPayload { return present(r, file) })
	return inertia.Render("admin/media/Index", inertia.Props{
		"files": files,
		"trash": q.Trash,
		"q":     strings.TrimSpace(q.Q),
		"kind":  q.Kind,
	})
}

type StoreForm struct {
	File *web.Upload `json:"file"`
}

func (f *StoreForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.File, rule.Required, rule.File),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[StoreForm]()
	if err != nil {
		return web.Fail(err)
	}
	file, err := saveUpload(r, form.File, form.File.Name, form.File.ContentType(), form.File.Size, nil)
	if err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.Created(present(r, file))
	}
	r.Session().Flash("status", "File uploaded.")
	return web.RedirectRoute("media.index")
}

type ChunkForm struct {
	UploadID string      `json:"upload_id"`
	Index    int         `json:"index"`
	Total    int         `json:"total"`
	Name     string      `json:"name"`
	Chunk    *web.Upload `json:"chunk"`
}

func (f *ChunkForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.UploadID, rule.Required, rule.Max(64)),
		rule.Field(&f.Index, rule.Required, rule.Min(0), rule.Func(chunkIndexOK)),
		rule.Field(&f.Total, rule.Required, rule.Min(1)),
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Chunk, rule.Required, rule.File),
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
	disk := storage.Use("local")
	chunkRel := "media/chunks/" + sanitizeFilename(form.UploadID)
	if err := writeChunk(r, disk, chunkRel+"/"+strconv.Itoa(form.Index)+".part", form.Chunk); err != nil {
		return web.Fail(err)
	}
	if form.Index == 0 {
		metaPath := tenancy.FilePath(r, chunkRel+"/meta.json")
		meta, _ := json.Marshal(map[string]string{"name": form.Name})
		if err := disk.Put(r, metaPath, meta); err != nil {
			return web.Fail(err)
		}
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
	metaPath := tenancy.FilePath(r, chunkRel+"/meta.json")
	if raw, err := disk.Get(r, metaPath); err == nil {
		var meta map[string]string
		if json.Unmarshal(raw, &meta) == nil && meta["name"] != "" {
			name = meta["name"]
		}
	}

	var assembled []byte
	for i := 0; i < form.Total; i++ {
		partPath := tenancy.FilePath(r, chunkRel+"/"+strconv.Itoa(i)+".part")
		part, err := disk.Get(r, partPath)
		if err != nil {
			return web.Fail(err)
		}
		assembled = append(assembled, part...)
	}

	mime := form.Chunk.ContentType()
	if mime == "" {
		mime = "application/octet-stream"
	}
	uploadID := form.UploadID
	file, err := saveBytes(r, assembled, name, mime, int64(len(assembled)), &uploadID)
	if err != nil {
		return web.Fail(err)
	}
	chunkDir := tenancy.FilePath(r, chunkRel)
	_ = disk.DeleteDirectory(r, chunkDir)
	return web.JSON(map[string]any{"complete": true, "file": present(r, file)})
}

func Destroy(r *web.Request) *web.Response {
	file, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).FromRoute(r, "mediaFile")
	if err != nil {
		return web.Fail(err)
	}
	if err := softdelete.Delete(r, &file); err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.NoContent()
	}
	r.Session().Flash("status", "File moved to trash.")
	return web.RedirectRoute("media.index")
}

// Restore brings back a soft-deleted media file.
func Restore(r *web.Request) *web.Response {
	file, err := model.Query[MediaFile]().Scope(softdelete.OnlyTrashed[MediaFile]).FromRoute(r, "mediaFile")
	if err != nil {
		return web.Fail(err)
	}
	if err := softdelete.Restore(r, &file); err != nil {
		return web.Fail(err)
	}
	r.Session().Flash("status", "File restored.")
	return web.Redirect("/media?trash=1")
}

// ForceDestroy permanently removes a soft-deleted media file and its disk object.
func ForceDestroy(r *web.Request) *web.Response {
	file, err := model.Query[MediaFile]().Scope(softdelete.OnlyTrashed[MediaFile]).FromRoute(r, "mediaFile")
	if err != nil {
		return web.Fail(err)
	}
	if err := tenancy.DeletePublic(r, file.Path); err != nil {
		return web.Fail(err)
	}
	if err := softdelete.ForceDelete(r, &file); err != nil {
		return web.Fail(err)
	}
	r.Session().Flash("status", "File permanently deleted.")
	return web.Redirect("/media?trash=1")
}

func APIIndex(r *web.Request) *web.Response {
	page, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).With("user").OrderByDesc("id").Paginate(r, r.Page(15))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(page.Map(func(file MediaFile) mediaPayload { return present(r, file) }))
}

func APIStore(r *web.Request) *web.Response {
	form, err := r.Validate[StoreForm]()
	if err != nil {
		return web.Fail(err)
	}
	file, err := saveUpload(r, form.File, form.File.Name, form.File.ContentType(), form.File.Size, nil)
	if err != nil {
		return web.Fail(err)
	}
	return web.Created(present(r, file))
}

func APIDestroy(r *web.Request) *web.Response {
	return Destroy(r)
}

func saveUpload(r *web.Request, upload *web.Upload, name, mime string, size int64, uploadID *string) (MediaFile, error) {
	stored, err := upload.Store(r, storage.Use("public"), tenancy.FilePath(r, "media"))
	if err != nil {
		return MediaFile{}, err
	}
	return createRecord(r, stored, name, mime, size, uploadID)
}

func saveBytes(r *web.Request, data []byte, name, mime string, size int64, uploadID *string) (MediaFile, error) {
	disk := storage.Use("public")
	stored := tenancy.FilePath(r, path.Join("media", uniqueName(name)))
	if err := disk.Put(r, stored, data); err != nil {
		return MediaFile{}, err
	}
	return createRecord(r, stored, name, mime, size, uploadID)
}

func createRecord(r *web.Request, storedPath, name, mime string, size int64, uploadID *string) (MediaFile, error) {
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

func uniqueName(name string) string {
	base := filepath.Base(name)
	if base == "" || base == "." {
		base = "upload.bin"
	}
	return uuid.New().String() + "_" + sanitizeFilename(base)
}

func sanitizeFilename(name string) string {
	name = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == 0 {
			return -1
		}
		return r
	}, name)
	if name == "" {
		return "upload.bin"
	}
	return name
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
