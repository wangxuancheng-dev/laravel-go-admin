package media

import (
	"context"
	"crypto/rand"
	"encoding/base64"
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

	"app/internal/i18n"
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
		return i18n.Invalid(r, "hours", "Public files can be shared with their own link.")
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
	if err := dropSharedCopies(r, share.MediaFileID); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}

// ShowShared serves the file a live share link names, to anyone. When the
// tenant stamps private images with their viewer, these are stamped with
// who shared them and when instead, as the viewer is unknown. That stamp is
// the same on every view, so the stamped image is drawn once and kept
// (sharedCopy): a visitor can't make the server redraw a large image at will.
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
	served := file.Path
	if s, ok, err := tenantViewerStamp(r, "Shared by "+sharedBy+" · link "+strconv.FormatInt(share.ID, 10), share.CreatedAt); err != nil {
		return web.Fail(err)
	} else if ok && isImage(file.Mime) {
		stampedCopy, stamped, err := makeStampedCopyOnce(r, file, VariantShared, s)
		if err != nil {
			return web.Fail(err)
		}
		if stamped {
			served = stampedCopy.Path
		}
	}
	return inlineFile(tenancy.PrivateDisk(r), served, file.Mime).
		WithHeader("Cache-Control", sharedFileCache).
		WithHeader("X-Robots-Tag", "noindex")
}

// sharedFileCache keeps shared copies out of shared caches, so a revoked
// link stops working for everyone at once.
const sharedFileCache = "private, no-store"

// makeStampedCopyOnce returns file's copy of kind stamped with s, making it
// on the first ask; stamped is false for an image s can't be drawn on.
func makeStampedCopyOnce(ctx context.Context, file MediaFile, kind string, s stamp) (MediaVariant, bool, error) {
	fp := s.fingerprint()
	existing, err := model.Query[MediaVariant]().
		Where("media_file_id", "=", file.ID).
		Where("kind", "=", kind).
		Where("fingerprint", "=", fp).
		First(ctx)
	if err == nil {
		return existing, true, nil
	}
	if !db.IsNotFound(err) {
		return MediaVariant{}, false, err
	}
	return makeStampedCopy(ctx, file, kind, s, fp)
}

// dropSharedCopies deletes a file's share-link copies. The links still live
// draw theirs again on their next view.
func dropSharedCopies(ctx context.Context, fileID int64) error {
	copies, err := model.Query[MediaVariant]().
		Where("media_file_id", "=", fileID).
		Where("kind", "=", VariantShared).
		Get(ctx)
	if err != nil || len(copies) == 0 {
		return err
	}
	return deleteVariants(ctx, copies)
}

// PruneSharedCopies deletes the share-link copies of files that no live link
// names any more, such as after the links expired.
func PruneSharedCopies(ctx context.Context) (int, error) {
	copies, err := model.Query[MediaVariant]().
		Where("kind", "=", VariantShared).
		WhereRaw("media_file_id not in (select media_file_id from media_shares where expires_at > ?)", date.Now(ctx).UTC()).
		Get(ctx)
	if err != nil || len(copies) == 0 {
		return 0, err
	}
	return len(copies), deleteVariants(ctx, copies)
}
