package feature_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"

	"app/internal/tenancy"
	"app/modules/articles"
	"app/modules/media"
)

var pngBytes = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89")

func TestMediaRefusesFilesABrowserWouldRun(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	for _, file := range []webtest.File{
		{Field: "file", Name: "photo.png", Content: []byte("<html><script>alert(1)</script></html>")},
		{Field: "file", Name: "logo.svg", Content: []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)},
	} {
		as.Upload("/admin/media", nil, file).AssertInvalid("file")
	}
	client.AssertDatabaseCount("media_files", 0)

	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "pixel.png", Content: pngBytes}).
		AssertRedirect("/admin/media")
	client.AssertDatabaseHas("media_files", db.Values{"name": "pixel.png", "mime": "image/png"})
}

func TestChunkedUploadsAreBoundedAndTypeChecked(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	chunk := func(id string, index, total int, content []byte) *webtest.Response {
		return as.Upload("/admin/media/chunks", url.Values{
			"upload_id": {id}, "index": {strconv.Itoa(index)}, "total": {strconv.Itoa(total)}, "name": {"page.png"},
		}, webtest.File{Field: "chunk", Name: "page.png", Content: content})
	}

	chunk("../escape", 0, 1, pngBytes).AssertInvalid("upload_id")
	chunk("too-many", 0, 100000, pngBytes).AssertInvalid("total")
	chunk("html-upload", 0, 1, []byte("<html><script>alert(1)</script></html>")).AssertInvalid("chunk")
	client.AssertDatabaseCount("media_files", 0)

	half := len(pngBytes) / 2
	chunk("png-upload", 0, 2, pngBytes[:half]).AssertOK().AssertJSON(map[string]any{"complete": false})
	chunk("png-upload", 1, 2, pngBytes[half:]).AssertOK().AssertJSON(map[string]any{"complete": true})
	client.AssertDatabaseHas("media_files", db.Values{"name": "page.png", "mime": "image/png", "size": len(pngBytes)})

	// Parts may arrive in any order; the file is joined in index order and
	// kept byte for byte, with the checksum of what was sent.
	contract := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("clause "), 4000)...)
	parts := [][]byte{contract[:9000], contract[9000:18000], contract[18000:]}
	for _, i := range []int{2, 0} {
		as.Upload("/admin/media/chunks", url.Values{
			"upload_id": {"pdf-upload"}, "index": {strconv.Itoa(i)}, "total": {"3"}, "name": {"contract.pdf"}, "visibility": {"private"},
		}, webtest.File{Field: "chunk", Name: "contract.pdf", Content: parts[i]}).AssertOK().AssertJSON(map[string]any{"complete": false})
	}
	as.Upload("/admin/media/chunks", url.Values{
		"upload_id": {"pdf-upload"}, "index": {"1"}, "total": {"3"}, "name": {"contract.pdf"}, "visibility": {"private"},
	}, webtest.File{Field: "chunk", Name: "contract.pdf", Content: parts[1]}).AssertOK().AssertJSONPath("complete", true)
	stored, err := model.Query[media.MediaFile]().Where("name", "=", "contract.pdf").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(contract)
	if stored.Mime != "application/pdf" || !stored.Private() || stored.Checksum != hex.EncodeToString(sum[:]) {
		t.Fatalf("stored %+v", stored)
	}
	if got, err := tenancy.GetPrivate(client.Context(), stored.Path); err != nil || !bytes.Equal(got, contract) {
		t.Fatalf("stored contents differ (%v)", err)
	}

	// While another request joins an upload's parts, a second last part
	// doesn't join them too.
	ctx := client.Context()
	joining := "media:joining:media/chunks/" + strconv.FormatInt(admin.ID, 10) + "/racing"
	if _, err := tenancy.Cache(ctx).Add(ctx, joining, true, time.Minute); err != nil {
		t.Fatal(err)
	}
	chunk("racing", 0, 1, pngBytes).AssertStatus(http.StatusConflict)
	client.AssertDatabaseMissing("media_files", db.Values{"upload_id": "racing"})
	if err := tenancy.Cache(ctx).Forget(ctx, joining); err != nil {
		t.Fatal(err)
	}
	chunk("racing", 0, 1, pngBytes).AssertOK().AssertJSONPath("complete", true)
}

func TestMediaSourceAndUsagesBlockDelete(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Upload("/admin/media", url.Values{"source": {"article"}}, webtest.File{Field: "file", Name: "hero.png", Content: pngBytes}).
		AssertRedirect("/admin/media")
	file, err := model.Query[media.MediaFile]().First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if file.Source != "article" {
		t.Fatalf("source=%q", file.Source)
	}

	body := "Intro\n\n![hero](" + media.Ref(file.ID) + ")"
	as.Post("/admin/articles", url.Values{
		"title": {"With image"}, "slug": {"with-image"}, "body": {body}, "published": {"1"},
	}).AssertRedirect("/admin/articles")
	client.AssertDatabaseHas("media_usages", db.Values{
		"media_file_id": file.ID, "usable_type": "article", "label": "With image",
	})

	as.Delete("/admin/media/"+strconv.FormatInt(file.ID, 10)).
		AssertRedirect("/admin/media").
		AssertFlash("error", "This file is still in use and can't be moved to trash.")
	alive, err := model.Query[media.MediaFile]().Find(client.Context(), file.ID)
	if err != nil {
		t.Fatal(err)
	}
	if alive.DeletedAt != nil {
		t.Fatal("in-use media must not be trashed")
	}

	article, err := model.Query[articles.Article]().Where("slug", "=", "with-image").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	as.Put("/admin/articles/"+strconv.FormatInt(article.ID, 10), url.Values{
		"title": {"With image"}, "slug": {"with-image"}, "body": {"No image now."}, "published": {"1"},
	}).AssertRedirect("/admin/articles")
	client.AssertDatabaseMissing("media_usages", db.Values{"media_file_id": file.ID})

	as.Delete("/admin/media/"+strconv.FormatInt(file.ID, 10)).
		AssertRedirect("/admin/media").
		AssertFlash("status", "File moved to trash.")
}

func TestMediaIndexFiltersBySourceAndUsage(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Upload("/admin/media", url.Values{"source": {"library"}}, webtest.File{Field: "file", Name: "lib.png", Content: pngBytes}).
		AssertRedirect("/admin/media")
	as.Upload("/admin/media", url.Values{"source": {"article"}}, webtest.File{Field: "file", Name: "art.png", Content: append(slices.Clone(pngBytes), 0)}).
		AssertRedirect("/admin/media")
	art, err := model.Query[media.MediaFile]().Where("name", "=", "art.png").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	as.Post("/admin/articles", url.Values{
		"title": {"Uses art"}, "slug": {"uses-art"}, "body": {"![x](" + media.Ref(art.ID) + ")"}, "published": {"0"},
	}).AssertRedirect("/admin/articles")

	as.Get("/admin/media?source=article").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("files.data", 1).First("files.data", func(file *webtest.JSON) {
			file.Equals("name", "art.png").Equals("source", "article").Etc()
		})
	})
	article, err := model.Query[articles.Article]().Where("slug", "=", "uses-art").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	as.Get("/admin/media").AssertOK().AssertDeferred("total").
		LoadDeferredProps().AssertProp("total", map[string]any{"count": 2, "more": false})
	as.Get("/admin/media?used=1").AssertOK().
		LoadDeferredProps().AssertProp("total", map[string]any{"count": 1, "more": false})
	as.Get("/admin/media?used=1").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Contains("sources", map[string]string{"value": "article", "label": "Article editor"})
		props.Count("files.data", 1).First("files.data", func(file *webtest.JSON) {
			file.Equals("name", "art.png").Equals("in_use", true).First("usages", func(usage *webtest.JSON) {
				usage.Equals("kind", "Article").
					Equals("href", "/admin/articles/"+strconv.FormatInt(article.ID, 10)+"/edit").
					Etc()
			}).Etc()
		})
	})
	as.Get("/admin/media?used=0&source=library").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("files.data", 1).First("files.data", func(file *webtest.JSON) {
			file.Equals("name", "lib.png").Etc()
		})
	})
}

func TestMediaOnlyAcceptsRegisteredSources(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).
		Upload("/admin/media", url.Values{"source": {"newsletter"}}, webtest.File{Field: "file", Name: "x.png", Content: pngBytes}).
		AssertInvalid("source")

	if err := media.SyncUsages(client.Context(), "newsletter", 1, "Unregistered", ""); err == nil {
		t.Fatal("expected an error for an unregistered usable type")
	}
	if err := media.SyncIDs(client.Context(), "newsletter", 1, "Unregistered", 1); err == nil {
		t.Fatal("expected an error for an unregistered usable type")
	}
}

func TestMediaIndexJSONListsImagesForPicker(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "hero.png", Content: pngBytes}).
		AssertRedirect("/admin/media")
	file, err := model.Query[media.MediaFile]().Where("name", "=", "hero.png").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	page := as.GetJSON("/admin/media?kind=image").AssertOK().JSON[struct {
		Data []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
			Ref  string `json:"ref"`
			URL  string `json:"url"`
		} `json:"data"`
		NextCursor *string `json:"next_cursor"`
		PrevCursor *string `json:"prev_cursor"`
	}]()
	if len(page.Data) != 1 || page.Data[0].ID != file.ID || page.Data[0].Ref != media.Ref(file.ID) || page.Data[0].URL == "" {
		t.Fatalf("picker JSON page = %+v", page.Data)
	}
}

func TestMediaIndexSearchesByNamePrefix(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "hero.png", Content: pngBytes}).
		AssertRedirect("/admin/media")
	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "logo.png", Content: pngBytes}).
		AssertRedirect("/admin/media")

	as.Get("/admin/media?q=her").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("files.data", 1).First("files.data", func(file *webtest.JSON) {
			file.Equals("name", "hero.png").Etc()
		})
	})
	as.Get("/admin/media?q=ero").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("files.data", 0)
	})
}

func TestTrashingMediaRemovesThePublicFile(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "pixel.png", Content: pngBytes}).
		AssertRedirect("/admin/media")
	file, err := model.Query[media.MediaFile]().First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	public := file.Path
	if ok, _ := storage.Use("public").Exists(client.Context(), public); !ok {
		t.Fatal("expected public object before trash")
	}
	as.Delete("/admin/media/" + strconv.FormatInt(file.ID, 10)).AssertRedirect("/admin/media")
	if ok, _ := storage.Use("public").Exists(client.Context(), public); ok {
		t.Fatal("trashed media must leave the public disk")
	}
	fresh, err := model.Query[media.MediaFile]().Find(client.Context(), file.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := storage.Use("local").Exists(client.Context(), fresh.Path); !ok {
		t.Fatal("expected quarantined object on the private disk")
	}
}

func TestArticleBodiesStoreStableMediaRefs(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Upload("/admin/media", url.Values{"source": {"article"}}, webtest.File{Field: "file", Name: "hero.png", Content: pngBytes}).
		AssertRedirect("/admin/media")
	file, err := model.Query[media.MediaFile]().First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	ref := media.Ref(file.ID)
	body := "Look:\n\n![hero](" + ref + ")"
	as.Post("/admin/articles", url.Values{
		"title": {"Stable ref"}, "slug": {"stable-ref"}, "body": {body}, "published": {"1"},
	}).AssertRedirect("/admin/articles")

	article, err := model.Query[articles.Article]().Where("slug", "=", "stable-ref").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if article.Body == nil || *article.Body != body {
		t.Fatalf("stored body=%q want %q", deref(article.Body), body)
	}

	base := filepath.Base(file.Path)
	as.Get("/admin/articles/" + strconv.FormatInt(article.ID, 10) + "/edit").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("article.body", body)
		props.Where("media_urls."+strconv.FormatInt(file.ID, 10), func(url string) bool {
			return strings.Contains(url, base)
		})
	})

	api := apiToken(t, client, "admin@example.com", "Admin123")
	shown := api.GetJSON("/api/v1/articles/" + strconv.FormatInt(article.ID, 10)).AssertOK()
	got := shown.JSON[struct {
		Body string `json:"body"`
	}]().Body
	if strings.Contains(got, ref) || !strings.Contains(got, base) {
		t.Fatalf("API body should resolve %s, got %q", ref, got)
	}
}

func deref(v *string) string {
	if v == nil {
		return "<nil>"
	}
	return *v
}

func TestAbandonedMediaChunksArePruned(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	disk := storage.Use("local")
	abandoned := tenancy.FilePath(ctx, "media/chunks/"+strconv.FormatInt(admin.ID, 10)+"/stale-upload/0.part")
	fresh := tenancy.FilePath(ctx, "media/chunks/"+strconv.FormatInt(admin.ID, 10)+"/live-upload/0.part")
	for _, path := range []string{abandoned, fresh} {
		if err := disk.Put(ctx, path, pngBytes); err != nil {
			t.Fatal(err)
		}
	}

	restore := media.SetChunkGraceForTest(24 * time.Hour)
	defer restore()
	if n, err := media.PruneAbandonedChunks(ctx); err != nil || n != 0 {
		t.Fatalf("within grace: pruned=%d err=%v", n, err)
	}
	if ok, _ := disk.Exists(ctx, abandoned); !ok {
		t.Fatal("expected abandoned upload kept within grace")
	}

	restore = media.SetChunkGraceForTest(-time.Hour)
	defer restore()
	if n, err := media.PruneAbandonedChunks(ctx); err != nil || n != 2 {
		t.Fatalf("past grace: pruned=%d err=%v; want 2", n, err)
	}
	for _, path := range []string{abandoned, fresh} {
		if ok, _ := disk.Exists(ctx, path); ok {
			t.Fatalf("expected %s removed", path)
		}
	}
}

func TestArticleBodiesWrittenBackByAPIKeepTheirMediaUsages(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	client.ActingAs(&admin).
		Upload("/admin/media", nil, webtest.File{Field: "file", Name: "hero.png", Content: pngBytes}).
		AssertRedirect("/admin/media")
	file, err := model.Query[media.MediaFile]().First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	api := apiToken(t, client, "admin@example.com", "Admin123")
	created := api.PostJSON("/api/v1/articles", map[string]any{
		"title": "Round trip", "slug": "round-trip", "published": true,
		"body": "![hero](" + media.Ref(file.ID) + ")",
	}).AssertCreated().JSON[struct {
		ID   int64  `json:"id"`
		Body string `json:"body"`
	}]()
	if strings.Contains(created.Body, "media:") {
		t.Fatalf("API should return resolved URLs, got %q", created.Body)
	}

	api.PutJSON("/api/v1/articles/"+strconv.FormatInt(created.ID, 10), map[string]any{
		"title": "Round trip", "slug": "round-trip", "published": true,
		"body": created.Body + " [docs](https://example.com/guide)",
	}).AssertOK()
	client.AssertDatabaseHas("media_usages", db.Values{"media_file_id": file.ID, "usable_type": "article"})

	api.PutJSON("/api/v1/articles/"+strconv.FormatInt(created.ID, 10), map[string]any{
		"title": "Round trip", "slug": "round-trip", "published": true,
		"body": "[docs](https://example.com/guide)",
	}).AssertOK()
	client.AssertDatabaseCount("media_usages", 0)
}
