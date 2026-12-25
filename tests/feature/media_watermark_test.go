package feature_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"path"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"

	"app/internal/tenancy"
	"app/modules/media"
	"app/modules/settings"
)

func photo(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 240, 160))
	for y := range 160 {
		for x := range 240 {
			img.Set(x, y, color.RGBA{30, 120, 200, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func turnViewerStampOn(t *testing.T, ctx context.Context) {
	t.Helper()
	if err := settings.PutMany(ctx, map[string]string{settings.KeyWatermarkViewer: "1"}); err != nil {
		t.Fatal(err)
	}
}

func watermarkCopies(t *testing.T, ctx context.Context, fileID int64) []media.MediaVariant {
	t.Helper()
	copies, err := model.Query[media.MediaVariant]().
		Where("media_file_id", "=", fileID).
		Where("kind", "=", media.VariantWatermark).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return copies
}

func newestMedia(t *testing.T, ctx context.Context) media.MediaFile {
	t.Helper()
	file, err := model.Query[media.MediaFile]().OrderByDesc("id").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func diskBytes(t *testing.T, ctx context.Context, disk, path string) []byte {
	t.Helper()
	data, err := storage.Use(disk).Get(ctx, path)
	if err != nil {
		t.Fatalf("%s:%s: %v", disk, path, err)
	}
	return data
}

func fileURL(id int64) string {
	return "/admin/media/" + strconv.FormatInt(id, 10) + "/file"
}

func apiFileURL(id int64) string {
	return "/api/v1/media/" + strconv.FormatInt(id, 10) + "/file"
}

func TestWatermarkSettingsAreManagedSeparately(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Put("/admin/settings/watermark", url.Values{"text": {"Acme"}, "position": {"tiled"}, "opacity": {"5"}}).
		AssertInvalid("opacity")
	as.Put("/admin/settings/watermark", url.Values{"text": {"Acme"}, "position": {"tiled"}, "opacity": {"55"}, "viewer": {"1"}, "logo": {"1"}}).
		AssertRedirect("/admin/settings")
	as.Get("/admin/settings").AssertOK().
		AssertProp("watermark.viewer", true).
		AssertProp("watermark.logo", true).
		AssertProp("watermark.position", "tiled").
		AssertProp("watermark.opacity", 55)

	api := apiToken(t, client, "admin@example.com", "Admin123")
	api.GetJSON("/api/v1/settings/watermark").AssertOK().AssertJSON(map[string]any{"viewer": true, "logo": true, "text": "Acme"})
	api.PutJSON("/api/v1/settings/watermark", map[string]any{"viewer": false, "logo": false, "position": "bottom-right", "opacity": 40}).
		AssertOK().AssertJSON(map[string]any{"viewer": false, "logo": false, "opacity": 40})

	// The site settings form doesn't carry watermark fields, so saving it must not reset them.
	turnViewerStampOn(t, client.Context())
	as.Put("/admin/settings", url.Values{"site_name": {"Acme"}, "default_timezone": {"UTC"}, "default_locale": {"en"}}).AssertRedirect("/admin/settings")
	wm, err := settings.LoadWatermark(client.Context())
	if err != nil || !wm.Viewer {
		t.Fatalf("watermark after saving site settings: %+v %v", wm, err)
	}

	viewer := userWith(t, client, "viewer@example.com", "settings.view")
	client.ActingAs(&viewer).
		Put("/admin/settings/watermark", url.Values{"position": {"tiled"}, "opacity": {"40"}}).
		AssertForbidden()
}

// servesPath reports whether body links the stored object; the host depends on the request.
func servesPath(body, stored string) bool {
	return strings.Contains(body, "/"+path.Base(stored)+")")
}

type apiArticle struct {
	ID   int64  `json:"id"`
	Body string `json:"body"`
}

func TestArticlesStampWithWorkspaceLogoWhenEnabled(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)

	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "mark.png", Content: photo(t)}).AssertRedirect("/admin/media")
	logo := newestMedia(t, ctx)
	as.Put("/admin/settings", url.Values{
		"site_name": {"Acme"}, "support_email": {"help@acme.test"}, "default_timezone": {"UTC"}, "default_locale": {"en"},
		"logo_media_id": {strconv.FormatInt(logo.ID, 10)},
	}).AssertRedirect("/admin/settings")
	as.Put("/admin/settings/watermark", url.Values{
		"text": {"Acme"}, "position": {"bottom-right"}, "opacity": {"40"}, "logo": {"1"},
	}).AssertRedirect("/admin/settings")

	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "photo.png", Content: photo(t)}).AssertRedirect("/admin/media")
	file := newestMedia(t, ctx)
	api := apiToken(t, client, "admin@example.com", "Admin123")
	article := map[string]any{
		"title": "Logo stamp", "slug": "logo-stamp", "published": true, "watermark_images": true,
		"body": "![photo](" + media.Ref(file.ID) + ")",
	}
	created := api.PostJSON("/api/v1/articles", article).AssertCreated().JSON[apiArticle]()
	copies := watermarkCopies(t, ctx, file.ID)
	if len(copies) != 1 {
		t.Fatalf("got %d copies", len(copies))
	}
	if bytes.Equal(diskBytes(t, ctx, "public", copies[0].Path), diskBytes(t, ctx, "public", file.Path)) {
		t.Fatal("logo stamp must change the copy")
	}

	as.Put("/admin/settings/watermark", url.Values{
		"text": {"Acme"}, "position": {"bottom-right"}, "opacity": {"40"}, "logo": {"0"},
	}).AssertRedirect("/admin/settings")
	api.PutJSON("/api/v1/articles/"+strconv.FormatInt(created.ID, 10), article).AssertOK()
	if n := len(watermarkCopies(t, ctx, file.ID)); n != 2 {
		t.Fatalf("turning logo off makes a new copy, got %d", n)
	}
}

func TestArticlesServeWatermarkedCopiesAndKeepOriginals(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)
	original := photo(t)

	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "photo.png", Content: original}).AssertRedirect("/admin/media")
	file := newestMedia(t, ctx)
	ref := "![photo](" + media.Ref(file.ID) + ")"
	if !bytes.Equal(diskBytes(t, ctx, "public", file.Path), original) {
		t.Fatal("uploads are stored as they are")
	}

	api := apiToken(t, client, "admin@example.com", "Admin123")
	plain := api.PostJSON("/api/v1/articles", map[string]any{
		"title": "Plain", "slug": "plain", "published": true, "body": ref,
	}).AssertCreated().JSON[apiArticle]()
	if !servesPath(plain.Body, file.Path) || len(watermarkCopies(t, ctx, file.ID)) != 0 {
		t.Fatalf("an article without watermarking serves the original, got %q", plain.Body)
	}

	article := map[string]any{"title": "Stamped", "slug": "stamped", "published": true, "watermark_images": true, "body": ref}
	stamped := api.PostJSON("/api/v1/articles", article).AssertCreated().JSON[apiArticle]()
	copies := watermarkCopies(t, ctx, file.ID)
	if len(copies) != 1 {
		t.Fatalf("saving makes one watermarked copy, got %d", len(copies))
	}
	copyURL := tenancy.PublicURL(ctx, copies[0].Path)
	if !servesPath(stamped.Body, copies[0].Path) || servesPath(stamped.Body, file.Path) {
		t.Fatalf("readers get the stamped copy, got %q", stamped.Body)
	}
	if bytes.Equal(diskBytes(t, ctx, "public", copies[0].Path), original) {
		t.Fatal("the copy carries the watermark")
	}
	if !bytes.Equal(diskBytes(t, ctx, "public", file.Path), original) {
		t.Fatal("the original is left unchanged")
	}

	articleURL := "/api/v1/articles/" + strconv.FormatInt(stamped.ID, 10)
	api.PutJSON(articleURL, article).AssertOK()
	api.GetJSON(articleURL).AssertOK().AssertJSONPath("body", stamped.Body)
	if n := len(watermarkCopies(t, ctx, file.ID)); n != 1 {
		t.Fatalf("saving or reading again reuses the copy, got %d copies", n)
	}

	as.Get("/admin/media?q=" + url.QueryEscape(copyURL)).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("files.data", 1).First("files.data", func(f *webtest.JSON) {
			f.Equals("id", file.ID).Count("variants", 1).Etc()
		}).Etc()
	})

	// An API client sending back the body it read still uses the original.
	api.PutJSON(articleURL, map[string]any{
		"title": "Stamped", "slug": "stamped", "published": true, "watermark_images": true, "body": stamped.Body,
	}).AssertOK()
	client.AssertDatabaseHas("media_usages", db.Values{"media_file_id": file.ID, "usable_type": "article", "usable_id": stamped.ID})

	if err := settings.PutMany(ctx, map[string]string{settings.KeyWatermarkText: "Other"}); err != nil {
		t.Fatal(err)
	}
	api.PutJSON(articleURL, article).AssertOK()
	if n := len(watermarkCopies(t, ctx, file.ID)); n != 2 {
		t.Fatalf("a changed watermark makes a new copy, got %d copies", n)
	}
}

func TestTrashingAFileDropsItsCopies(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)
	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "photo.png", Content: photo(t)}).AssertRedirect("/admin/media")
	file := newestMedia(t, ctx)

	api := apiToken(t, client, "admin@example.com", "Admin123")
	article := map[string]any{
		"title": "Stamped", "slug": "stamped", "published": true, "watermark_images": true,
		"body": "![photo](" + media.Ref(file.ID) + ")",
	}
	created := api.PostJSON("/api/v1/articles", article).AssertCreated().JSON[apiArticle]()
	copies := watermarkCopies(t, ctx, file.ID)
	if len(copies) != 1 {
		t.Fatalf("got %d copies", len(copies))
	}

	id := strconv.FormatInt(file.ID, 10)
	as.Delete("/admin/media/" + id).AssertRedirect("/admin/media")
	if len(watermarkCopies(t, ctx, file.ID)) != 1 {
		t.Fatal("a file in use can't be trashed")
	}

	article["body"] = "no images"
	api.PutJSON("/api/v1/articles/"+strconv.FormatInt(created.ID, 10), article).AssertOK()
	as.Delete("/admin/media/" + id).AssertRedirect("/admin/media")
	if len(watermarkCopies(t, ctx, file.ID)) != 0 {
		t.Fatal("trashing a file drops its copies")
	}
	if ok, _ := storage.Use("public").Exists(ctx, copies[0].Path); ok {
		t.Fatal("the copy's object is deleted too")
	}
}

func TestPrivateFilesAreServedOnlyThroughTheApp(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)
	original := photo(t)

	as.Upload("/admin/media", url.Values{"visibility": {"private"}}, webtest.File{Field: "file", Name: "contract.png", Content: original}).
		AssertRedirect("/admin/media")
	file := newestMedia(t, ctx)
	if !file.Private() {
		t.Fatalf("visibility=%q", file.Visibility)
	}
	if ok, _ := storage.Use("public").Exists(ctx, file.Path); ok {
		t.Fatal("a private file must not be on the public disk")
	}
	if !bytes.Equal(diskBytes(t, ctx, "local", file.Path), original) {
		t.Fatal("a private file is kept unchanged on the private disk")
	}

	as.Get("/admin/media").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.First("files.data", func(f *webtest.JSON) {
			f.Equals("url", fileURL(file.ID)).Equals("visibility", "private").Missing("path").Etc()
		}).Etc()
	})

	plain := as.Get(fileURL(file.ID)).AssertOK().AssertHeaderContains("Cache-Control", "private")
	if plain.Body != string(original) {
		t.Fatal("without the viewer stamp, the file is served as stored")
	}

	turnViewerStampOn(t, ctx)
	viewed := as.Get(fileURL(file.ID)).AssertOK().AssertHeader("Content-Type", "image/png")
	if viewed.Body == string(original) {
		t.Fatal("with the viewer stamp on, a private image is stamped with its viewer")
	}
	if _, err := png.Decode(strings.NewReader(viewed.Body)); err != nil {
		t.Fatalf("stamped image doesn't decode: %v", err)
	}

	editor := userWith(t, client, "reader@example.com", "media.view")
	client.ActingAs(&editor).Get(fileURL(file.ID)).AssertOK()
	outsider := userWith(t, client, "outsider@example.com", "dashboard.view")
	client.ActingAs(&outsider).Get(fileURL(file.ID)).AssertForbidden()
	client.NewBrowser().Get(fileURL(file.ID)).AssertRedirect("/login")

	api := apiToken(t, client, "admin@example.com", "Admin123")
	api.GetJSON("/api/v1/media").AssertOK().AssertJSONPath("data.0.url", apiFileURL(file.ID))
	api.Get(apiFileURL(file.ID)).AssertOK().AssertHeader("Content-Type", "image/png")

	as.Delete("/admin/media/" + strconv.FormatInt(file.ID, 10)).AssertRedirect("/admin/media")
	as.Get(fileURL(file.ID)).AssertNotFound()
	as.Post("/admin/media/"+strconv.FormatInt(file.ID, 10)+"/restore", nil).AssertRedirect("/admin/media?trash=1")
	as.Get(fileURL(file.ID)).AssertOK()
}

func TestLinksToPrivateFilesCountAsUsages(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Upload("/admin/media", url.Values{"visibility": {"private"}}, webtest.File{Field: "file", Name: "plan.png", Content: photo(t)}).
		AssertRedirect("/admin/media")
	file := newestMedia(t, client.Context())

	api := apiToken(t, client, "admin@example.com", "Admin123")
	created := api.PostJSON("/api/v1/articles", map[string]any{
		"title": "Plan", "slug": "plan", "published": false, "body": "![plan](" + media.Ref(file.ID) + ")",
	}).AssertCreated().JSON[struct {
		ID   int64  `json:"id"`
		Body string `json:"body"`
	}]()
	if !strings.Contains(created.Body, apiFileURL(file.ID)) {
		t.Fatalf("API body should link the private file through the API, got %q", created.Body)
	}
	client.AssertDatabaseHas("media_usages", db.Values{"media_file_id": file.ID, "usable_type": "article"})

	api.PutJSON("/api/v1/articles/"+strconv.FormatInt(created.ID, 10), map[string]any{
		"title": "Plan", "slug": "plan", "published": false, "body": created.Body,
	}).AssertOK()
	client.AssertDatabaseHas("media_usages", db.Values{"media_file_id": file.ID, "usable_type": "article"})
}

// A share link's stamp names who shared it and when, so it's drawn on the
// first view and the stored copy answers every later one.
func TestShareLinksServeOneStampedCopy(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)
	turnViewerStampOn(t, ctx)
	original := photo(t)
	as.Upload("/admin/media", url.Values{"visibility": {"private"}}, webtest.File{Field: "file", Name: "plan.png", Content: original}).
		AssertRedirect("/admin/media")
	file := newestMedia(t, ctx)
	sharedCopies := func() []media.MediaVariant {
		t.Helper()
		copies, err := model.Query[media.MediaVariant]().
			Where("media_file_id", "=", file.ID).Where("kind", "=", media.VariantShared).Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return copies
	}
	share := func() string {
		t.Helper()
		link, err := url.Parse(as.PostJSON("/admin/media/"+strconv.FormatInt(file.ID, 10)+"/shares", map[string]any{"hours": 24}).
			AssertCreated().JSON[struct {
			URL string `json:"url"`
		}]().URL)
		if err != nil {
			t.Fatal(err)
		}
		return link.Path
	}

	first := share()
	viewed := client.Get(first).AssertOK().AssertHeader("Content-Type", "image/png").AssertHeaderContains("Cache-Control", "no-store")
	if viewed.Body == string(original) {
		t.Fatal("a shared private image is stamped")
	}
	if _, err := png.Decode(strings.NewReader(viewed.Body)); err != nil {
		t.Fatalf("stamped image doesn't decode: %v", err)
	}
	if got := client.Get(first).AssertOK().Body; got != viewed.Body || len(sharedCopies()) != 1 {
		t.Fatalf("a second view serves the stored copy; %d copies", len(sharedCopies()))
	}
	as.GetJSON("/admin/media?ids=" + strconv.FormatInt(file.ID, 10)).AssertOK().AssertJSONMissingPath("data.0.variants")

	second := share()
	client.Get(second).AssertOK()
	if len(sharedCopies()) != 2 {
		t.Fatal("each link has its own stamp")
	}

	revoked, err := model.Query[media.MediaShare]().OrderByDesc("id").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	as.DeleteJSON("/admin/media-shares/" + strconv.FormatInt(revoked.ID, 10)).AssertNoContent()
	if len(sharedCopies()) != 0 {
		t.Fatal("revoking a link drops the file's share copies")
	}
	client.Get(first).AssertOK()
	if len(sharedCopies()) != 1 {
		t.Fatal("a live link draws its copy again")
	}

	if _, err := model.Query[media.MediaShare]().Where("media_file_id", "=", file.ID).
		Update(ctx, db.Values{"expires_at": time.Now().UTC().Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if n, err := media.PruneSharedCopies(ctx); err != nil || n != 1 || len(sharedCopies()) != 0 {
		t.Fatalf("pruned %d, err %v; copies of ended links are deleted", n, err)
	}
}
