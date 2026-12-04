package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/webtest"
)

var pngBytes = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89")

func TestMediaRefusesFilesABrowserWouldRun(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	for _, file := range []webtest.File{
		{Field: "file", Name: "photo.png", Content: []byte("<html><script>alert(1)</script></html>")},
		{Field: "file", Name: "logo.svg", Content: []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)},
	} {
		as.Upload("/media", nil, file).AssertInvalid("file")
	}
	client.AssertDatabaseCount("media_files", 0)

	as.Upload("/media", nil, webtest.File{Field: "file", Name: "pixel.png", Content: pngBytes}).
		AssertRedirect("/media")
	client.AssertDatabaseHas("media_files", db.Values{"name": "pixel.png", "mime": "image/png"})
}

func TestChunkedUploadsAreBoundedAndTypeChecked(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	chunk := func(id string, index, total int, content []byte) *webtest.Response {
		return as.Upload("/media/chunks", url.Values{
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
}
