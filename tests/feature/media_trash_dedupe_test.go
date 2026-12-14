package feature_test

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"

	"app/internal/i18n"
	"app/internal/softdelete"
	"app/modules/media"
)

func TestTrashIsPurgedAfterItsRetentionPeriod(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)

	as.Upload("/media", nil, webtest.File{Field: "file", Name: "old.png", Content: photo(t)}).AssertRedirect("/media")
	old := newestMedia(t, ctx)
	as.Upload("/media", nil, webtest.File{Field: "file", Name: "recent.txt", Content: []byte("recent")}).AssertRedirect("/media")
	recent := newestMedia(t, ctx)
	for _, file := range []media.MediaFile{old, recent} {
		as.Delete("/media/" + strconv.FormatInt(file.ID, 10)).AssertRedirect("/media")
	}
	old, err := model.Query[media.MediaFile]().Where("id", "=", old.ID).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, &old, db.Values{
		"deleted_at": date.Now(ctx).UTC().AddDate(0, 0, -media.TrashDays-1),
	}); err != nil {
		t.Fatal(err)
	}

	purged, err := media.PurgeTrash(ctx)
	if err != nil || purged != 1 {
		t.Fatalf("purged %d, %v; want 1", purged, err)
	}
	if n, _ := model.Query[media.MediaFile]().Where("id", "=", old.ID).Count(ctx); n != 0 {
		t.Fatal("a file trashed longer than the retention period is deleted")
	}
	if exists, _ := storage.Use("local").Exists(ctx, old.Path); exists {
		t.Fatal("its stored object is deleted too")
	}
	if n, _ := model.Query[media.MediaFile]().Scope(softdelete.OnlyTrashed[media.MediaFile]).Where("id", "=", recent.ID).Count(ctx); n != 1 {
		t.Fatal("a recently trashed file stays restorable")
	}
}

func TestUploadingTheSameBytesReusesTheFile(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)
	content := []byte("quarterly figures")
	alive := func() int {
		n, err := model.Query[media.MediaFile]().Scope(softdelete.Alive[media.MediaFile]).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	as.Upload("/media", nil, webtest.File{Field: "file", Name: "report.txt", Content: content}).AssertRedirect("/media")
	first := newestMedia(t, ctx)
	as.Upload("/media", nil, webtest.File{Field: "file", Name: "copy.txt", Content: content}).
		AssertRedirect("/media").
		AssertFlash("status", i18n.T(context.Background(), "media.already_in_library"))
	if alive() != 1 {
		t.Fatal("the same bytes again are not stored twice")
	}

	api := apiToken(t, client, "admin@example.com", "Admin123")
	api.Upload("/api/v1/media", nil, webtest.File{Field: "file", Name: "again.txt", Content: content}).
		AssertStatus(http.StatusOK).
		AssertJSONPath("id", float64(first.ID)).
		AssertJSONPath("existing", true)

	as.Upload("/media", url.Values{"visibility": {"private"}}, webtest.File{Field: "file", Name: "secret.txt", Content: content}).
		AssertRedirect("/media")
	if alive() != 2 {
		t.Fatal("a private upload doesn't reuse a public file")
	}

	as.Delete("/media/" + strconv.FormatInt(first.ID, 10)).AssertRedirect("/media")
	as.Upload("/media", nil, webtest.File{Field: "file", Name: "report.txt", Content: content}).AssertRedirect("/media")
	if newestMedia(t, ctx).ID == first.ID {
		t.Fatal("a trashed file isn't handed back for a new upload")
	}
}
