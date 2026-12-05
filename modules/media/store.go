package media

import (
	"context"
	"path"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/tenancy"
	"app/models"
	"app/modules/settings"
)

type uploadOptions struct {
	Source   string
	Private  bool
	UploadID *string
}

// saveBytes stores data, unchanged, under a random name with the detected
// extension, so the client's filename never decides how the file is served.
// Private files go to the private disk and are only served through the app.
func saveBytes(r *web.Request, data []byte, name, extension, mime string, opts uploadOptions) (MediaFile, error) {
	file := MediaFile{
		Name:       filepath.Base(name),
		Mime:       mime,
		Size:       int64(len(data)),
		Source:     NormalizeSource(opts.Source),
		Visibility: VisibilityPublic,
		UploadID:   opts.UploadID,
	}
	disk, dir := tenancy.PublicDisk(r), "media"
	if opts.Private {
		file.Visibility = VisibilityPrivate
		disk, dir = tenancy.PrivateDisk(r), "media/private"
	}
	file.Path = tenancy.FilePath(r, path.Join(dir, uuid.New().String()+"."+extension))
	if err := disk.Put(r, file.Path, data); err != nil {
		return MediaFile{}, err
	}

	userID, err := authorID(r)
	if err != nil {
		removeObjects(r, file)
		return MediaFile{}, err
	}
	file.UserID = userID
	if file.Mime == "" {
		file.Mime = "application/octet-stream"
	}
	if err := model.Create(r, &file); err != nil {
		removeObjects(r, file)
		return MediaFile{}, err
	}
	return file, nil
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
	wm, err := settings.LoadWatermark(ctx)
	if err != nil {
		return stamp{}, err
	}
	return stamp{
		Text:    wm.StampText(ctx),
		Tiled:   wm.Position == settings.WatermarkTiled,
		Opacity: float64(wm.Opacity) / 100,
	}, nil
}

// viewerStamp marks a private image with who is looking and when, so a leaked
// screenshot or download names its source. It is always tiled, which is
// harder to crop out than a corner mark.
func viewerStamp(r *web.Request) (stamp, bool, error) {
	wm, err := settings.LoadWatermark(r)
	if err != nil || !wm.Viewer {
		return stamp{}, false, err
	}
	viewer := "API client"
	if user := models.CurrentUser(r); user != nil {
		viewer = user.Name + " · " + user.Email
	} else if authz.IsService(r) {
		viewer = "API client " + authz.ServiceName(r)
	}
	return stamp{
		Text:    viewer + " · " + date.Now(r).UTC().Format("2006-01-02 15:04 UTC"),
		Tiled:   true,
		Opacity: float64(wm.Opacity) / 100,
	}, true, nil
}

func isImage(mime string) bool {
	return strings.HasPrefix(mime, "image/")
}
