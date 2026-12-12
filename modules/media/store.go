package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"io"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
)

type uploadOptions struct {
	Source   string
	Alt      string
	Private  bool
	FolderID *int64
	UploadID *string
}

// saveContents stores src under a random name with the detected extension,
// so the client's filename never decides how the file is served. Private
// files go to the private disk and are only served through the app, and are
// kept byte for byte; a public image loses its camera metadata first
// (prepare). Images get scaled copies in the background (MakeSizes).
// Uploading bytes the library already holds, with the same visibility,
// returns that file instead of storing a second copy, and stored false.
func saveContents(r *web.Request, src io.ReadSeeker, name, extension, mime string, opts uploadOptions) (file MediaFile, stored bool, err error) {
	visibility := VisibilityPublic
	if opts.Private {
		visibility = VisibilityPrivate
	}
	data, err := prepare(src, mime, opts.Private)
	if err != nil {
		return MediaFile{}, false, err
	}
	if same, ok, err := identicalFile(r, data.checksum, visibility); err != nil || ok {
		return same, false, err
	}
	if err := ensureRoom(r, data.size); err != nil {
		return MediaFile{}, false, err
	}
	file = MediaFile{
		Name:       filepath.Base(name),
		Alt:        opts.Alt,
		Mime:       mime,
		Size:       data.size,
		Checksum:   data.checksum,
		Source:     NormalizeSource(opts.Source),
		Visibility: visibility,
		FolderID:   opts.FolderID,
		UploadID:   opts.UploadID,
	}
	disk, dir := storageFor(r, file.Private())
	key := tenancy.FilePath(r, path.Join(dir, uuid.New().String()+"."+extension))
	file.Path = key
	if err := disk.WriteStream(r, key, data.r); err != nil {
		return MediaFile{}, false, err
	}

	userID, err := authorID(r)
	if err != nil {
		removeObjects(r, file)
		return MediaFile{}, false, err
	}
	file.UserID = userID
	if file.Mime == "" {
		file.Mime = "application/octet-stream"
	}
	if err := model.Create(r, &file); err != nil {
		removeObjects(r, file)
		return MediaFile{}, false, err
	}
	forgetUsedBytes(r)
	queueSizes(r, file)
	return file, true, nil
}

func checksumOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// storageFor is the disk and directory a file of that visibility lives in.
func storageFor(ctx context.Context, private bool) (*storage.Disk, string) {
	if private {
		return tenancy.PrivateDisk(ctx), "media/private"
	}
	return tenancy.PublicDisk(ctx), "media"
}

var errInUse = errors.New("media: file is in use")

// changeVisibility moves a live file to the other disk. Going public strips
// its camera metadata as an upload would; going private is refused while
// records use the file, since their readers would lose it. Copies are made
// again on the new side.
func changeVisibility(ctx context.Context, file *MediaFile, visibility string) error {
	if file.Visibility == visibility {
		return nil
	}
	private := visibility == VisibilityPrivate
	if private {
		if count, err := usageCount(ctx, file.ID); err != nil {
			return err
		} else if count > 0 {
			return errInUse
		}
	}
	data, err := readFile(ctx, *file)
	if err != nil {
		return err
	}
	if !private {
		data = stripMetadata(data, file.Mime)
	}
	disk, dir := storageFor(ctx, private)
	stored := tenancy.FilePath(ctx, path.Join(dir, uuid.New().String()+path.Ext(file.Path)))
	if err := disk.Put(ctx, stored, data); err != nil {
		return err
	}
	if err := dropVariants(ctx, file.ID); err != nil {
		_ = disk.Delete(ctx, stored)
		return err
	}
	old := *file
	if err := model.Update(ctx, file, db.Values{
		"path":       stored,
		"visibility": visibility,
		"size":       int64(len(data)),
		"checksum":   checksumOf(data),
	}); err != nil {
		_ = disk.Delete(ctx, stored)
		return err
	}
	forgetUsedBytes(ctx)
	removeObjects(ctx, old)
	file.Variants = nil
	queueSizes(ctx, *file)
	return nil
}

// identicalFile finds a live file with the given contents and visibility.
func identicalFile(ctx context.Context, checksum, visibility string) (MediaFile, bool, error) {
	file, err := model.Query[MediaFile]().
		Scope(softdelete.Alive[MediaFile]).
		Where("checksum", "=", checksum).
		Where("visibility", "=", visibility).
		With("variants").
		First(ctx)
	if db.IsNotFound(err) {
		return MediaFile{}, false, nil
	}
	return file, err == nil, err
}

// removeObjects deletes the file's own disk object.
func removeObjects(ctx context.Context, file MediaFile) {
	if file.Path != "" {
		_ = tenancy.DeletePrivate(ctx, file.Path)
		_ = tenancy.DeletePublic(ctx, file.Path)
	}
}

// tenantStamp is the tenant's watermark as stamped on published copies.
func tenantStamp(ctx context.Context) (stamp, error) {
	wm, err := loadWatermark(ctx)
	if err != nil {
		return stamp{}, err
	}
	s := stamp{
		Text:    wm.Text,
		Tiled:   wm.Tiled,
		Opacity: float64(wm.Opacity) / 100,
	}
	if wm.Logo && wm.LogoMediaID > 0 {
		logo, key, err := loadStampLogo(ctx, wm.LogoMediaID)
		if err != nil {
			return stamp{}, err
		}
		s.Logo, s.logoKey = logo, key
	}
	return s, nil
}

func loadStampLogo(ctx context.Context, id int64) (image.Image, string, error) {
	file, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).Find(ctx, id)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, "", nil
		}
		return nil, "", err
	}
	if file.Private() || !isImage(file.Mime) {
		return nil, "", nil
	}
	data, err := readFile(ctx, file)
	if err != nil {
		return nil, "", err
	}
	img, _, err := decodeImage(data)
	if err != nil {
		return nil, "", nil
	}
	key := file.Checksum
	if key == "" {
		key = strconv.FormatInt(file.ID, 10)
	}
	return img, key, nil
}

// viewerStamp marks a private image with who is looking and when, so a leaked
// screenshot or download names its source. It is always tiled, which is
// harder to crop out than a corner mark.
func viewerStamp(r *web.Request) (stamp, bool, error) {
	viewer := "API client"
	if user := models.CurrentUser(r); user != nil {
		viewer = user.Name + " · " + user.Email
	} else if authz.IsService(r) {
		viewer = "API client " + authz.ServiceName(r)
	}
	return tenantViewerStamp(r, viewer, date.Now(r))
}

// tenantViewerStamp stamps who text with the time at, when the tenant has
// viewer stamps on.
func tenantViewerStamp(r *web.Request, who string, at time.Time) (stamp, bool, error) {
	wm, err := loadWatermark(r)
	if err != nil || !wm.Viewer || !Protected(r) {
		return stamp{}, false, err
	}
	return stamp{
		Text:    who + " · " + at.UTC().Format("2006-01-02 15:04 UTC"),
		Tiled:   true,
		Opacity: float64(wm.Opacity) / 100,
	}, true, nil
}

func isImage(mime string) bool {
	return strings.HasPrefix(mime, "image/")
}
