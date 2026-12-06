package media

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
)

// shareDurations are the lifetimes, in hours, a share link may be given.
var shareDurations = []int{1, 24, 7 * 24, 30 * 24}

type sharePayload struct {
	MediaShare
	// URL is only known when the link is made: just its hash is stored.
	URL string `json:"url,omitempty"`
}

// ShareIndex lists a file's links that haven't expired.
func ShareIndex(r *web.Request) *web.Response {
	file, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).FromRoute(r, "mediaFile")
	if err != nil {
		return web.Fail(err)
	}
	shares, err := model.Query[MediaShare]().
		Where("media_file_id", "=", file.ID).
		Where("expires_at", ">", date.Now(r).UTC()).
		With("user").
		OrderByDesc("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"data": shares})
}

type ShareForm struct {
	Hours int `json:"hours"`
}

func (f *ShareForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Hours, rule.Required, rule.In(shareDurations...)))
}

// ShareStore makes a link that opens a private file without signing in.
// Public files already have one.
func ShareStore(r *web.Request) *web.Response {
	file, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).FromRoute(r, "mediaFile")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ShareForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !file.Private() {
		return web.Invalid("hours", "Public files can be shared with their own link.")
	}
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(401)
	}
	secret := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, secret); err != nil {
		return web.Fail(err)
	}
	token := base64.RawURLEncoding.EncodeToString(secret)
	share := MediaShare{
		MediaFileID: file.ID,
		UserID:      user.ID,
		TokenHash:   checksumOf([]byte(token)),
		ExpiresAt:   date.Now(r).UTC().Add(time.Duration(form.Hours) * time.Hour),
	}
	if err := model.Create(r, &share); err != nil {
		return web.Fail(err)
	}
	link, err := urls.Route(r, "public.media.shared", "token", token)
	if err != nil {
		return web.Fail(err)
	}
	return web.Created(sharePayload{MediaShare: share, URL: link})
}

// ShareDestroy revokes a link before it expires.
func ShareDestroy(r *web.Request) *web.Response {
	share, err := model.Query[MediaShare]().FromRoute(r, "mediaShare")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &share); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}

// ShowShared serves the file a live share link names, to anyone. When the
// tenant stamps private images with their viewer, these are stamped with
// who shared them instead, as the viewer is unknown.
func ShowShared(r *web.Request) *web.Response {
	share, err := model.Query[MediaShare]().
		Where("token_hash", "=", checksumOf([]byte(r.PathValue("token")))).
		Where("expires_at", ">", date.Now(r).UTC()).
		With("user").
		First(r)
	if db.IsNotFound(err) {
		return web.Abort(404)
	}
	if err != nil {
		return web.Fail(err)
	}
	file, err := model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).Where("id", "=", share.MediaFileID).First(r)
	if db.IsNotFound(err) {
		return web.Abort(404)
	}
	if err != nil {
		return web.Fail(err)
	}
	if !file.Private() {
		return web.Redirect(tenancy.PublicURL(r, file.Path))
	}

	sharedBy := "unknown"
	if share.User != nil {
		sharedBy = share.User.Name + " · " + share.User.Email
	}
	if s, ok, err := tenantViewerStamp(r, "Shared by "+sharedBy+" · link "+strconv.FormatInt(share.ID, 10)); err != nil {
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
			}).WithHeader("Content-Type", mime).WithHeader("Cache-Control", sharedFileCache).WithHeader("X-Robots-Tag", "noindex")
		case !errors.Is(err, errUnsupportedImage):
			return web.Fail(err)
		}
	}
	return web.DiskFile(tenancy.PrivateDisk(r), file.Path).
		WithHeader("Cache-Control", sharedFileCache).
		WithHeader("X-Robots-Tag", "noindex")
}

// sharedFileCache keeps shared copies out of shared caches, so a revoked
// link stops working for everyone at once.
const sharedFileCache = "private, no-store"
