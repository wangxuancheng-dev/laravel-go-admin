package feature_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"

	"app/internal/softdelete"
	"app/modules/media"
)

// jpegWithComment is a JPEG carrying text in a comment segment, which is
// camera-style metadata the library strips from public images.
func jpegWithComment(t *testing.T, text string) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 32, 24)), nil); err != nil {
		t.Fatal(err)
	}
	plain := buf.Bytes()
	segment := []byte{0xFF, 0xFE, 0, 0}
	binary.BigEndian.PutUint16(segment[2:], uint16(len(text)+2))
	out := append([]byte{0xFF, 0xD8}, segment...)
	out = append(out, text...)
	return append(out, plain[2:]...)
}

func largePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 90, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func mediaPath(id int64, rest string) string {
	return "/admin/media/" + strconv.FormatInt(id, 10) + rest
}

func TestPublicImagesLoseTheirCameraMetadata(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)
	secret := "GPS 52.3702N 4.8952E"

	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "beach.jpg", Content: jpegWithComment(t, secret)}).
		AssertRedirect("/admin/media")
	public := newestMedia(t, ctx)
	if bytes.Contains(diskBytes(t, ctx, "public", public.Path), []byte(secret)) {
		t.Fatal("a public photo is stored without its metadata")
	}

	original := jpegWithComment(t, secret+" private")
	as.Upload("/admin/media", url.Values{"visibility": {"private"}}, webtest.File{Field: "file", Name: "scan.jpg", Content: original}).
		AssertRedirect("/admin/media")
	private := newestMedia(t, ctx)
	if !bytes.Equal(diskBytes(t, ctx, "local", private.Path), original) {
		t.Fatal("a private file is kept byte for byte")
	}

	as.Put(mediaPath(private.ID, ""), url.Values{"visibility": {"public"}}).AssertOK()
	private, _ = model.Query[media.MediaFile]().Where("id", "=", private.ID).First(ctx)
	if private.Visibility != media.VisibilityPublic {
		t.Fatal("the file is public now")
	}
	moved := diskBytes(t, ctx, "public", private.Path)
	if bytes.Contains(moved, []byte(secret)) {
		t.Fatal("making a file public strips its metadata as an upload would")
	}
	if sum := sha256.Sum256(moved); private.Size != int64(len(moved)) || private.Checksum != hex.EncodeToString(sum[:]) {
		t.Fatalf("size %d checksum %s don't describe the stored %d bytes", private.Size, private.Checksum, len(moved))
	}
}

func TestLargeImagesGetAMediumCopy(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)

	as.Upload("/admin/media", url.Values{"visibility": {"private"}}, webtest.File{Field: "file", Name: "wide.png", Content: largePNG(t, 1600, 900)}).
		AssertRedirect("/admin/media")
	large := newestMedia(t, ctx)
	medium, err := model.Query[media.MediaVariant]().Where("media_file_id", "=", large.ID).Where("kind", "=", media.VariantMedium).First(ctx)
	if err != nil {
		t.Fatal("a large image gets a medium copy")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(diskBytes(t, ctx, "local", medium.Path)))
	if err != nil || cfg.Width != 1280 || cfg.Height != 720 {
		t.Fatalf("medium copy is %dx%d (%v), want 1280x720", cfg.Width, cfg.Height, err)
	}
	as.Get(mediaPath(large.ID, "/medium")).AssertOK().AssertHeaderContains("Cache-Control", "private")

	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "small.png", Content: photo(t)}).AssertRedirect("/admin/media")
	small := newestMedia(t, ctx)
	if n, _ := model.Query[media.MediaVariant]().Where("media_file_id", "=", small.ID).Where("kind", "=", media.VariantMedium).Count(ctx); n != 0 {
		t.Fatal("an image that already fits needs no medium copy")
	}

	as.Get("/admin/media").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("files.data", func(files []map[string]any) bool {
			links := map[float64]any{}
			for _, file := range files {
				links[file["id"].(float64)] = file["medium_url"]
			}
			return links[float64(large.ID)] == mediaPath(large.ID, "/medium") && links[float64(small.ID)] == nil
		}).Etc()
	})
}

func TestEditingAFile(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)

	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "IMG_0001.png", Content: photo(t)}).AssertRedirect("/admin/media")
	file := newestMedia(t, ctx)
	as.Post("/admin/media-folders", url.Values{"name": {"Banners"}}).AssertOK()
	folder, err := model.Query[media.MediaFolder]().Where("name", "=", "Banners").First(ctx)
	if err != nil {
		t.Fatal(err)
	}

	as.Put(mediaPath(file.ID, ""), url.Values{
		"name": {"Spring banner"}, "alt": {"Tulips in a field"}, "folder_id": {strconv.FormatInt(folder.ID, 10)},
	}).AssertOK().AssertFlash("status", "File updated.")
	client.AssertDatabaseHas("media_files", db.Values{
		"id": file.ID, "name": "Spring banner", "alt": "Tulips in a field", "folder_id": folder.ID, "visibility": "public",
	})

	as.Post("/admin/articles", url.Values{
		"title": {"Spring"}, "slug": {"spring"}, "body": {"![x](" + media.Ref(file.ID) + ")"}, "published": {"1"},
	}).AssertRedirect("/admin/articles")
	as.Put(mediaPath(file.ID, ""), url.Values{"visibility": {"private"}}).AssertInvalid("visibility")

	api := apiToken(t, client, "admin@example.com", "Admin123")
	api.PutJSON("/api/v1/media/"+strconv.FormatInt(file.ID, 10), map[string]any{"folder_id": nil}).
		AssertOK().
		AssertJSONPath("name", "Spring banner").
		AssertJSONPath("folder_id", nil)
}

func TestFoldersOrganizeTheLibrary(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)

	as.Post("/admin/media-folders", url.Values{"name": {"Logos"}}).AssertOK()
	as.Post("/admin/media-folders", url.Values{"name": {"Logos"}}).AssertInvalid("name")
	folder, err := model.Query[media.MediaFolder]().Where("name", "=", "Logos").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	folderID := strconv.FormatInt(folder.ID, 10)

	as.Upload("/admin/media", url.Values{"folder_id": {folderID}}, webtest.File{Field: "file", Name: "logo.txt", Content: []byte("logo")}).
		AssertRedirect("/admin/media")
	inFolder := newestMedia(t, ctx)
	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "loose.txt", Content: []byte("loose")}).AssertRedirect("/admin/media")

	as.Get("/admin/media?folder=" + folderID).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("files.data", 1).First("files.data", func(file *webtest.JSON) {
			file.Equals("name", "logo.txt").Etc()
		}).Where("folders", func(folders []map[string]any) bool {
			return len(folders) == 1 && folders[0]["files_count"] == float64(1)
		}).Etc()
	})
	as.Get("/admin/media?folder=none").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("files.data", 1).First("files.data", func(file *webtest.JSON) {
			file.Equals("name", "loose.txt").Etc()
		}).Etc()
	})

	as.Put("/admin/media-folders/"+folderID, url.Values{"name": {"Brand"}}).AssertOK()
	as.Delete("/admin/media-folders/" + folderID).AssertRedirect("/admin/media")
	client.AssertDatabaseMissing("media_folders", db.Values{"id": folder.ID})
	client.AssertDatabaseHas("media_files", db.Values{"id": inFolder.ID, "folder_id": nil})
}

func TestBulkActions(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)

	var ids []int64
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: name, Content: []byte(name)}).AssertRedirect("/admin/media")
		ids = append(ids, newestMedia(t, ctx).ID)
	}
	as.Post("/admin/articles", url.Values{
		"title": {"Uses c"}, "slug": {"uses-c"}, "body": {"[c](" + media.Ref(ids[2]) + ")"}, "published": {"0"},
	}).AssertRedirect("/admin/articles")

	as.Post("/admin/media-folders", url.Values{"name": {"Docs"}}).AssertOK()
	folder, _ := model.Query[media.MediaFolder]().Where("name", "=", "Docs").First(ctx)
	as.PostJSON("/admin/media/bulk-update", map[string]any{"ids": ids, "folder_id": folder.ID}).AssertOK()
	if n, _ := model.Query[media.MediaFile]().Where("folder_id", "=", folder.ID).Count(ctx); n != 3 {
		t.Fatalf("%d files moved, want 3", n)
	}
	as.PostJSON("/admin/media/bulk-update", map[string]any{"ids": ids, "visibility": "private"}).
		AssertOK().
		AssertFlash("error", "Files in use stay public and were skipped.")
	if n, _ := model.Query[media.MediaFile]().Where("visibility", "=", "private").Count(ctx); n != 2 {
		t.Fatalf("%d files private, want 2", n)
	}

	as.PostJSON("/admin/media/bulk-destroy", map[string]any{"ids": ids}).
		AssertOK().
		AssertFlash("error", "Files still in use were skipped.")
	trashed := func() int {
		n, _ := model.Query[media.MediaFile]().Scope(softdelete.OnlyTrashed[media.MediaFile]).Count(ctx)
		return n
	}
	if trashed() != 2 {
		t.Fatalf("%d trashed, want 2", trashed())
	}
	as.PostJSON("/admin/media/bulk-restore", map[string]any{"ids": ids[:1]}).AssertOK().AssertFlash("status", "Files restored.")
	as.PostJSON("/admin/media/bulk-force-destroy", map[string]any{"ids": ids}).AssertOK().AssertFlash("status", "Files permanently deleted.")
	if trashed() != 0 {
		t.Fatal("trashed files are gone")
	}
	if n, _ := model.Query[media.MediaFile]().Count(ctx); n != 2 {
		t.Fatalf("%d files left, want the restored one and the one in use", n)
	}
}

func TestShareLinksOpenAPrivateFileUntilTheyEndOrAreRevoked(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)

	as.Upload("/admin/media", url.Values{"visibility": {"private"}}, webtest.File{Field: "file", Name: "contract.pdf", Content: []byte("%PDF-1.7 contract")}).
		AssertRedirect("/admin/media")
	file := newestMedia(t, ctx)

	created := as.PostJSON(mediaPath(file.ID, "/shares"), map[string]any{"hours": 24}).AssertCreated()
	link, err := url.Parse(created.JSON[struct {
		URL string `json:"url"`
	}]().URL)
	if err != nil || link.Path == "" {
		t.Fatalf("share URL: %v", err)
	}
	opened := client.Get(link.Path).AssertOK().AssertHeaderContains("Cache-Control", "no-store")
	if opened.Body != "%PDF-1.7 contract" {
		t.Fatal("anyone with the link gets the file")
	}
	as.GetJSON(mediaPath(file.ID, "/shares")).AssertOK().AssertJSONPath("data.0.user.id", float64(admin.ID))

	share, err := model.Query[media.MediaShare]().Where("media_file_id", "=", file.ID).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, &share, db.Values{"expires_at": date.Now(ctx).UTC().Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	client.Get(link.Path).AssertNotFound()

	second := as.PostJSON(mediaPath(file.ID, "/shares"), map[string]any{"hours": 1}).AssertCreated()
	again, _ := url.Parse(second.JSON[struct {
		URL string `json:"url"`
		ID  int64  `json:"id"`
	}]().URL)
	client.Get(again.Path).AssertOK()
	revoked, _ := model.Query[media.MediaShare]().OrderByDesc("id").First(ctx)
	as.DeleteJSON("/admin/media-shares/" + strconv.FormatInt(revoked.ID, 10)).AssertNoContent()
	client.Get(again.Path).AssertNotFound()

	third := as.PostJSON(mediaPath(file.ID, "/shares"), map[string]any{"hours": 1}).AssertCreated()
	trashedLink, _ := url.Parse(third.JSON[struct {
		URL string `json:"url"`
	}]().URL)
	as.Delete(mediaPath(file.ID, "")).AssertRedirect("/admin/media")
	client.Get(trashedLink.Path).AssertNotFound()

	as.PostJSON(mediaPath(file.ID, "/shares"), map[string]any{"hours": 5}).AssertStatus(http.StatusNotFound)
	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "open.txt", Content: []byte("open")}).AssertRedirect("/admin/media")
	as.PostJSON(mediaPath(newestMedia(t, ctx).ID, "/shares"), map[string]any{"hours": 24}).AssertInvalid("hours")
	if exists, _ := storage.Use("public").Exists(ctx, file.Path); exists {
		t.Fatal("a private file never reaches the public disk")
	}
}

// PDFs open in the browser's viewer, which refuses a sandboxed document, and
// the console reads text through the app whichever disk the file is on.
func TestPDFsAndTextAreServedForPreview(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)

	as.Upload("/admin/media", url.Values{"visibility": {"private"}}, webtest.File{Field: "file", Name: "contract.pdf", Content: []byte("%PDF-1.7 contract")}).
		AssertRedirect("/admin/media")
	pdf := newestMedia(t, ctx)
	opened := as.Get(mediaPath(pdf.ID, "/file")).AssertOK().
		AssertHeader("Content-Type", "application/pdf").
		AssertHeaderContains("Content-Disposition", "inline")
	if csp := opened.Header.Get("Content-Security-Policy"); strings.Contains(csp, "sandbox") || !strings.Contains(csp, "frame-ancestors 'self'") {
		t.Fatalf("a PDF may be framed by the console but not sandboxed, got %q", csp)
	}
	link := as.PostJSON(mediaPath(pdf.ID, "/shares"), map[string]any{"hours": 1}).AssertCreated().JSON[struct {
		URL string `json:"url"`
	}]().URL
	shared, _ := url.Parse(link)
	if csp := client.Get(shared.Path).AssertOK().Header.Get("Content-Security-Policy"); strings.Contains(csp, "sandbox") {
		t.Fatalf("a shared PDF opens in the viewer too, got %q", csp)
	}

	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "notes.txt", Content: []byte("public notes")}).AssertRedirect("/admin/media")
	text := newestMedia(t, ctx)
	read := as.Get(mediaPath(text.ID, "/file")).AssertOK().
		AssertHeader("Content-Type", "text/plain").
		AssertHeaderContains("Content-Security-Policy", "sandbox")
	if read.Body != "public notes" {
		t.Fatalf("a public text file is read through the app, got %q", read.Body)
	}
}

// A file's copies (thumbnail, medium, watermarked) and share links all point
// back at it, go with it to trash, and come back (copies only) on restore.
func TestTrashingAFileTakesEverythingMadeFromIt(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)
	variantsOf := func(id int64) []media.MediaVariant {
		variants, err := model.Query[media.MediaVariant]().Where("media_file_id", "=", id).Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return variants
	}
	kinds := func(variants []media.MediaVariant) map[string]bool {
		out := map[string]bool{}
		for _, v := range variants {
			out[v.Kind] = true
		}
		return out
	}

	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "hero.png", Content: largePNG(t, 1600, 900)}).AssertRedirect("/admin/media")
	public := newestMedia(t, ctx)
	if err := media.PrepareWatermarks(ctx, "![x]("+media.Ref(public.ID)+")"); err != nil {
		t.Fatal(err)
	}
	copies := variantsOf(public.ID)
	if got := kinds(copies); !got[media.VariantThumb] || !got[media.VariantMedium] || !got[media.VariantWatermark] {
		t.Fatalf("want thumb, medium and watermark copies of the original, got %v", got)
	}

	as.Delete(mediaPath(public.ID, "")).AssertRedirect("/admin/media")
	if len(variantsOf(public.ID)) != 0 {
		t.Fatal("trashing drops every copy")
	}
	for _, copy := range copies {
		if exists, _ := storage.Use("public").Exists(ctx, copy.Path); exists {
			t.Fatalf("%s copy still on disk", copy.Kind)
		}
	}
	as.Post(mediaPath(public.ID, "/restore"), nil).AssertRedirect("/admin/media?trash=1")
	if got := kinds(variantsOf(public.ID)); !got[media.VariantThumb] || !got[media.VariantMedium] {
		t.Fatalf("restoring makes the scaled copies again, got %v", got)
	}

	as.Upload("/admin/media", url.Values{"visibility": {"private"}}, webtest.File{Field: "file", Name: "plan.png", Content: largePNG(t, 1400, 800)}).
		AssertRedirect("/admin/media")
	private := newestMedia(t, ctx)
	as.PostJSON(mediaPath(private.ID, "/shares"), map[string]any{"hours": 24}).AssertCreated()
	privateCopies := variantsOf(private.ID)
	as.Delete(mediaPath(private.ID, "")).AssertRedirect("/admin/media")
	if n, _ := model.Query[media.MediaShare]().Where("media_file_id", "=", private.ID).Count(ctx); n != 0 {
		t.Fatal("trashing revokes the file's share links")
	}
	for _, copy := range privateCopies {
		if exists, _ := storage.Use("local").Exists(ctx, copy.Path); exists {
			t.Fatalf("private %s copy still on disk", copy.Kind)
		}
	}

	as.Delete(mediaPath(private.ID, "/force")).AssertRedirect("/admin/media?trash=1")
	if exists, _ := storage.Use("local").Exists(ctx, private.Path); exists {
		t.Fatal("deleting for good removes the original too")
	}
	client.AssertDatabaseMissing("media_files", db.Values{"id": private.ID})
}

func TestReplacingAFileKeepsItsIDAndReferences(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)

	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "banner.png", Content: photo(t)}).AssertRedirect("/admin/media")
	file := newestMedia(t, ctx)
	oldThumb, _ := thumbOf(t, ctx, file.ID)
	as.Post("/admin/articles", url.Values{
		"title": {"Banner"}, "slug": {"banner"}, "body": {"![b](" + media.Ref(file.ID) + ")"}, "published": {"1"},
	}).AssertRedirect("/admin/articles")

	replacement := largePNG(t, 1500, 600)
	as.Upload(mediaPath(file.ID, "/replacement"), nil, webtest.File{Field: "file", Name: "new.png", Content: replacement}).
		AssertOK().
		AssertFlash("status", "File replaced.")
	replaced, err := model.Query[media.MediaFile]().Where("id", "=", file.ID).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if replaced.Path == file.Path || replaced.Name != "banner.png" || replaced.Size != int64(len(replacement)) {
		t.Fatalf("contents swapped under the same record: %+v", replaced)
	}
	if !bytes.Equal(diskBytes(t, ctx, "public", replaced.Path), replacement) {
		t.Fatal("the new contents are stored")
	}
	if exists, _ := storage.Use("public").Exists(ctx, file.Path); exists {
		t.Fatal("the old contents are deleted")
	}
	if exists, _ := storage.Use("public").Exists(ctx, oldThumb.Path); exists {
		t.Fatal("the old thumbnail is deleted")
	}
	if thumb, ok := thumbOf(t, ctx, file.ID); !ok || thumb.ID == oldThumb.ID {
		t.Fatal("a new thumbnail is made")
	}
	client.AssertDatabaseHas("media_usages", db.Values{"media_file_id": file.ID})

	api := apiToken(t, client, "admin@example.com", "Admin123")
	read := api.GetJSON("/api/v1/articles").AssertOK().JSON[struct {
		Data []struct {
			Body string `json:"body"`
		} `json:"data"`
	}]()
	if len(read.Data) == 0 || !servesPath(read.Data[0].Body, replaced.Path) {
		t.Fatalf("the article shows the new contents through the same ref: %+v", read)
	}

	as.Upload(mediaPath(file.ID, "/replacement"), nil, webtest.File{Field: "file", Name: "notes.txt", Content: []byte("text")}).
		AssertInvalid("file")

	chunked := largePNG(t, 300, 200)
	half := len(chunked) / 2
	for i, part := range [][]byte{chunked[:half], chunked[half:]} {
		as.Upload("/admin/media/chunks", url.Values{
			"upload_id": {"swap"}, "index": {strconv.Itoa(i)}, "total": {"2"}, "name": {"swap.png"},
			"replaces": {strconv.FormatInt(file.ID, 10)},
		}, webtest.File{Field: "chunk", Name: "swap.png", Content: part}).AssertOK()
	}
	again, _ := model.Query[media.MediaFile]().Where("id", "=", file.ID).First(ctx)
	if again.Size != int64(len(chunked)) {
		t.Fatal("a chunked upload can replace a file too")
	}
	if n, _ := model.Query[media.MediaFile]().Count(ctx); n != 1 {
		t.Fatalf("%d files, want the one that was replaced", n)
	}
}

func TestScaledCopiesAreMadeInTheBackground(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	queued := queuetest.New(client, queuetest.Only(media.MakeSizes{}))

	client.ActingAs(&admin).
		Upload("/admin/media", nil, webtest.File{Field: "file", Name: "wide.png", Content: largePNG(t, 1600, 900)}).
		AssertRedirect("/admin/media")
	file := newestMedia(t, ctx)
	if _, ok := thumbOf(t, ctx, file.ID); ok {
		t.Fatal("the upload doesn't wait for its copies")
	}
	queued.AssertPushed(func(job queuetest.Job[media.MakeSizes]) bool { return job.Job.FileID == file.ID })

	client.ActingAs(&admin).
		Upload("/admin/media", nil, webtest.File{Field: "file", Name: "notes.txt", Content: []byte("notes")}).
		AssertRedirect("/admin/media")
	queued.AssertPushedTimes[media.MakeSizes](1)

	queuetest.Attempt(t, ctx, media.MakeSizes{FileID: file.ID}).AssertSucceeded()
	queuetest.Attempt(t, ctx, media.MakeSizes{FileID: file.ID}).AssertSucceeded()
	n, err := model.Query[media.MediaVariant]().Where("media_file_id", "=", file.ID).Count(ctx)
	if err != nil || n != 2 {
		t.Fatalf("%d copies (%v), want a thumbnail and a medium copy, made once", n, err)
	}
	queuetest.Attempt(t, ctx, media.MakeSizes{FileID: 999}).AssertSucceeded()
}

func TestStoredObjectsWithoutARowArePruned(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)

	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "kept.png", Content: photo(t)}).AssertRedirect("/admin/media")
	kept := newestMedia(t, ctx)
	thumb, _ := thumbOf(t, ctx, kept.ID)
	as.Upload("/admin/media", url.Values{"visibility": {"private"}}, webtest.File{Field: "file", Name: "trashed.txt", Content: []byte("trashed")}).
		AssertRedirect("/admin/media")
	trashed := newestMedia(t, ctx)
	as.Delete(mediaPath(trashed.ID, "")).AssertRedirect("/admin/media")

	orphans := map[string]string{
		"public": "media/crashed-upload.png",
		"local":  "media/private/variants/lost-copy.png",
	}
	for disk, path := range orphans {
		if err := storage.Use(disk).Put(ctx, path, []byte("orphan")); err != nil {
			t.Fatal(err)
		}
	}

	if n, err := media.PruneOrphanObjects(ctx); err != nil || n != 0 {
		t.Fatalf("pruned %d (%v); a fresh object may still be getting its row", n, err)
	}
	client.Travel(25 * time.Hour)
	if n, err := media.PruneOrphanObjects(ctx); err != nil || n != 2 {
		t.Fatalf("pruned %d (%v), want the 2 orphans", n, err)
	}
	for disk, path := range orphans {
		if exists, _ := storage.Use(disk).Exists(ctx, path); exists {
			t.Fatalf("%s:%s is pruned", disk, path)
		}
	}
	for disk, path := range map[string]string{"public": kept.Path, "local": trashed.Path} {
		if exists, _ := storage.Use(disk).Exists(ctx, path); !exists {
			t.Fatalf("%s:%s belongs to a file and stays", disk, path)
		}
	}
	if exists, _ := storage.Use("public").Exists(ctx, thumb.Path); !exists {
		t.Fatal("a copy with a row stays")
	}
}

func TestFindingAFileAmongOnesWithTheSameName(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)
	editor := userWith(t, client, "editor@example.com", "media.view", "media.manage")

	upload := func(as *laraveltest.Client, content []byte) media.MediaFile {
		as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "image.png", Content: content}).AssertRedirect("/admin/media")
		return newestMedia(t, ctx)
	}
	beach := upload(as, largePNG(t, 64, 48))
	tulips := upload(as, largePNG(t, 48, 64))
	cat := upload(client.ActingAs(&editor), largePNG(t, 50, 50))
	as.Put(mediaPath(tulips.ID, ""), url.Values{"alt": {"Tulips in a field"}}).AssertOK()
	as.Post("/admin/articles", url.Values{
		"title": {"Summer at the beach"}, "slug": {"summer"}, "body": {"![b](" + media.Ref(beach.ID) + ")"}, "published": {"0"},
	}).AssertRedirect("/admin/articles")

	found := func(query string) []int64 {
		t.Helper()
		page := as.GetJSON("/admin/media?" + query).AssertOK().JSON[struct {
			Data []struct {
				ID     int64 `json:"id"`
				Width  *int  `json:"width"`
				Height *int  `json:"height"`
			} `json:"data"`
		}]()
		ids := make([]int64, len(page.Data))
		for i, file := range page.Data {
			ids[i] = file.ID
		}
		return ids
	}
	for _, tc := range []struct {
		query string
		want  []int64
	}{
		{"q=image", []int64{cat.ID, tulips.ID, beach.ID}},
		{"q=Tulips", []int64{tulips.ID}},
		{"q=" + url.QueryEscape("Summer at"), []int64{beach.ID}},
		{"q=" + url.QueryEscape("#"+strconv.FormatInt(cat.ID, 10)), []int64{cat.ID}},
		{"q=" + url.QueryEscape(media.Ref(tulips.ID)), []int64{tulips.ID}},
		{"mine=1", []int64{tulips.ID, beach.ID}},
		{"kind=image_no_alt", []int64{cat.ID, beach.ID}},
		{"ids=" + strconv.FormatInt(beach.ID, 10) + "," + strconv.FormatInt(cat.ID, 10), []int64{cat.ID, beach.ID}},
	} {
		if got := found(tc.query); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.query, got, tc.want)
		}
	}

	file, _ := model.Query[media.MediaFile]().Where("id", "=", tulips.ID).First(ctx)
	if file.Width == nil || file.Height == nil || *file.Width != 48 || *file.Height != 64 {
		t.Fatalf("an image records its size, got %v×%v", file.Width, file.Height)
	}
}

func TestUploadsCanStartWithAltText(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)

	as.Upload("/admin/media", url.Values{"alt": {"Summer at the beach"}}, webtest.File{Field: "file", Name: "Summer at the beach-20261206-090507.png", Content: photo(t)}).
		AssertRedirect("/admin/media")
	if file := newestMedia(t, ctx); file.Alt != "Summer at the beach" {
		t.Fatalf("alt %q, want the one sent with the upload", file.Alt)
	}

	as.Upload("/admin/media/chunks", url.Values{
		"upload_id": {"with-alt"}, "index": {"0"}, "total": {"1"}, "name": {"tulips.png"}, "alt": {"Tulips"},
	}, webtest.File{Field: "chunk", Name: "tulips.png", Content: largePNG(t, 30, 20)})
	if file := newestMedia(t, ctx); file.Alt != "Tulips" {
		t.Fatalf("alt %q, want the one sent with a chunked upload", file.Alt)
	}
}

func TestTheArticleAPIGivesTheSizeOfEachImage(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)

	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "wide.png", Content: largePNG(t, 1600, 900)}).AssertRedirect("/admin/media")
	wide := newestMedia(t, ctx)
	as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: "small.png", Content: photo(t)}).AssertRedirect("/admin/media")
	small := newestMedia(t, ctx)
	mediumCopy, err := model.Query[media.MediaVariant]().Where("media_file_id", "=", wide.ID).Where("kind", "=", media.VariantMedium).First(ctx)
	if err != nil {
		t.Fatal(err)
	}

	api := apiToken(t, client, "admin@example.com", "Admin123")
	created := api.PostJSON("/api/v1/articles", map[string]any{
		"title": "Sizes", "slug": "sizes", "published": true,
		"body": "![w](" + media.Ref(wide.ID) + ") ![s](" + media.Ref(small.ID) + ")",
	}).AssertCreated().JSON[struct {
		ID     int64             `json:"id"`
		Images []media.BodyImage `json:"images"`
	}]()

	shown := func(path string) media.BodyImage {
		t.Helper()
		for _, img := range created.Images {
			if strings.HasSuffix(img.URL, path) {
				return img
			}
		}
		t.Fatalf("no image for %s in %+v", path, created.Images)
		return media.BodyImage{}
	}
	got := shown(wide.Path)
	if got.Width != 1600 || got.Height != 900 {
		t.Fatalf("want 1600x900, got %+v", got)
	}
	medium, ok := strings.CutSuffix(got.Srcset, " 1280w, "+got.URL+" 1600w")
	if !ok || !strings.HasSuffix(medium, mediumCopy.Path) {
		t.Fatalf("srcset %q offers the medium copy, then the image", got.Srcset)
	}
	if got := shown(small.Path); got.Width != 240 || got.Height != 160 || got.Srcset != "" {
		t.Fatalf("a small image has one size, got %+v", got)
	}
}

func TestArticlesShowTheLibrarysAltTextWhereTheyHaveNoneOfTheirOwn(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)

	width := 20
	upload := func(name string) media.MediaFile {
		width++
		as.Upload("/admin/media", nil, webtest.File{Field: "file", Name: name, Content: largePNG(t, width, 10)}).AssertRedirect("/admin/media")
		return newestMedia(t, ctx)
	}
	empty, named, captioned, bare := upload("empty.png"), upload("beach.png"), upload("own.png"), upload("bare.png")
	for _, file := range []media.MediaFile{empty, named, captioned} {
		as.Put(mediaPath(file.ID, ""), url.Values{"alt": {"Library [alt] " + file.Name}}).AssertOK()
	}

	body := "![](" + media.Ref(empty.ID) + ") ![beach](" + media.Ref(named.ID) + ") ![My caption](" +
		media.Ref(captioned.ID) + ") ![bare](" + media.Ref(bare.ID) + ")"
	api := apiToken(t, client, "admin@example.com", "Admin123")
	shown := api.PostJSON("/api/v1/articles", map[string]any{"title": "Alts", "slug": "alts", "published": true, "body": body}).
		AssertCreated().JSON[struct {
		Body string `json:"body"`
	}]().Body

	for _, want := range []string{"![Library alt empty.png](", "![Library alt beach.png](", "![My caption](", "![bare]("} {
		if !strings.Contains(shown, want) {
			t.Errorf("body %q lacks %q", shown, want)
		}
	}
}
