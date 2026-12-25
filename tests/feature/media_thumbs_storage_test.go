package feature_test

import (
	"bytes"
	"context"
	"image/png"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/crypt"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"

	"app/internal/quota"
	"app/internal/tenancy"
	"app/modules/media"
)

func thumbOf(t *testing.T, ctx context.Context, fileID int64) (media.MediaVariant, bool) {
	t.Helper()
	thumbs, err := model.Query[media.MediaVariant]().
		Where("media_file_id", "=", fileID).
		Where("kind", "=", media.VariantThumb).
		Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(thumbs) == 0 {
		return media.MediaVariant{}, false
	}
	return thumbs[0], true
}

func TestImagesGetThumbnails(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)

	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "photo.png", Content: photo(t)}).AssertRedirect("/admin/media")
	public := newestMedia(t, ctx)
	thumb, ok := thumbOf(t, ctx, public.ID)
	if !ok {
		t.Fatal("an uploaded image gets a thumbnail")
	}
	if _, err := png.Decode(bytes.NewReader(diskBytes(t, ctx, "public", thumb.Path))); err != nil {
		t.Fatalf("thumbnail doesn't decode: %v", err)
	}

	as.Upload("/admin/media", url.Values{"visibility": {"private"}}, webtest.File{Field: "file", Name: "plan.png", Content: photo(t)}).
		AssertRedirect("/admin/media")
	private := newestMedia(t, ctx)
	privateThumb, ok := thumbOf(t, ctx, private.ID)
	if !ok {
		t.Fatal("a private image gets a thumbnail too")
	}
	if exists, _ := storage.Use("public").Exists(ctx, privateThumb.Path); exists {
		t.Fatal("a private file's thumbnail stays off the public disk")
	}
	thumbRoute := "/admin/media/" + strconv.FormatInt(private.ID, 10) + "/thumb"
	served := as.Get(thumbRoute).AssertOK().AssertHeaderContains("Cache-Control", "private")
	if served.Body != string(diskBytes(t, ctx, "local", privateThumb.Path)) {
		t.Fatal("the thumb route serves the private thumbnail")
	}
	outsider := userWith(t, client, "outsider@example.com", "dashboard.view")
	client.ActingAs(&outsider).Get(thumbRoute).AssertForbidden()

	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "notes.txt", Content: []byte("plain notes")}).AssertRedirect("/admin/media")
	if _, ok := thumbOf(t, ctx, newestMedia(t, ctx).ID); ok {
		t.Fatal("files that aren't images get no thumbnail")
	}

	as.Get("/admin/media").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("files.data", func(files []map[string]any) bool {
			links := map[float64]string{}
			for _, file := range files {
				link, _ := file["thumb_url"].(string)
				links[file["id"].(float64)] = link
			}
			return strings.HasSuffix(links[float64(public.ID)], thumb.Path) &&
				links[float64(private.ID)] == thumbRoute
		}).Etc()
	})

	api := apiToken(t, client, "admin@example.com", "Admin123")
	api.GetJSON("/api/v1/media?q=plan").AssertOK().AssertJSONPath("data.0.thumb_url", strings.Replace(thumbRoute, "/admin", "/api/v1", 1))

	id := strconv.FormatInt(public.ID, 10)
	as.Delete("/admin/media/" + id).AssertRedirect("/admin/media")
	if _, ok := thumbOf(t, ctx, public.ID); ok {
		t.Fatal("trashing a file drops its thumbnail")
	}
	as.Post("/admin/media/"+id+"/restore", nil).AssertRedirect("/admin/media?trash=1")
	if _, ok := thumbOf(t, ctx, public.ID); !ok {
		t.Fatal("restoring a file makes its thumbnail again")
	}
}

func TestUploadsStopAtThePlansStorageLimit(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	provisionAcme(t, client)
	if err := quota.SaveMatrix(client.Context(), map[string]quota.Limits{
		"free":       {quota.StorageMB: 1},
		"pro":        {quota.StorageMB: 1},
		"enterprise": {quota.StorageMB: 1},
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { quota.Invalidate(client.Context()) })

	api := apiTokenAt(t, client, acmeURL+"/api/v1/tokens", "owner@acme.test", "AcmeSecret1")
	first := bytes.Repeat([]byte("a,b\n"), 150_000) // 600 KB of CSV
	second := bytes.Repeat([]byte("c,d\n"), 150_000)
	api.Upload(acmeURL+"/api/v1/media", nil, webtest.File{Field: "file", Name: "first.csv", Content: first}).AssertCreated()
	api.Upload(acmeURL+"/api/v1/media", nil, webtest.File{Field: "file", Name: "again.csv", Content: first}).
		AssertOK().AssertJSONPath("existing", true)
	refused := api.Upload(acmeURL+"/api/v1/media", nil, webtest.File{Field: "file", Name: "second.csv", Content: second}).
		AssertStatus(http.StatusUnprocessableEntity)
	if !strings.Contains(refused.Body, "Your plan's storage is full. Delete files or upgrade the plan.") {
		t.Fatalf("want the storage message, got %s", refused.Body)
	}
	api.Upload(acmeURL+"/api/v1/media", nil, webtest.File{Field: "file", Name: "small.txt", Content: []byte("fits")}).
		AssertCreated()
}

func TestTenantsWithTheirOwnBucketHaveNoStorageLimit(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	if err := quota.SaveMatrix(client.Context(), map[string]quota.Limits{
		"free": {quota.StorageMB: 1}, "pro": {quota.StorageMB: 1}, "enterprise": {quota.StorageMB: 1},
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { quota.Invalidate(client.Context()) })

	ctx, err := tenancy.Enter(client.Context(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	if got := quota.StorageLimit(ctx); got != 1<<20 {
		t.Fatalf("limit %d, want the plan's 1 MB on platform storage", got)
	}

	cfg := crypt.NewEncrypted("encrypted-config")
	tenant.StorageConfig = &cfg
	if ctx, err = tenancy.Enter(client.Context(), tenant); err != nil {
		t.Fatal(err)
	}
	if got := quota.StorageLimit(ctx); got != 0 {
		t.Fatalf("limit %d, want none for a tenant's own bucket", got)
	}
}
