package media

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestThumbnailFitsTheBoxAndKeepsProportions(t *testing.T) {
	for _, tc := range []struct {
		name      string
		data      []byte
		w, h      int
		ext, mime string
	}{
		{"wide jpeg", encoded(t, func(b *bytes.Buffer) error { return jpeg.Encode(b, solid(640, 400), nil) }), 192, 120, "jpg", "image/jpeg"},
		{"tall png", encoded(t, func(b *bytes.Buffer) error { return png.Encode(b, solid(300, 600)) }), 96, 192, "png", "image/png"},
		{"small png", encoded(t, func(b *bytes.Buffer) error { return png.Encode(b, solid(40, 30)) }), 40, 30, "png", "image/png"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, ext, mime, err := thumbnail(tc.data)
			if err != nil {
				t.Fatal(err)
			}
			if ext != tc.ext || mime != tc.mime {
				t.Fatalf("got %s %s", ext, mime)
			}
			cfg, _, err := image.DecodeConfig(bytes.NewReader(out))
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Width != tc.w || cfg.Height != tc.h {
				t.Fatalf("got %dx%d, want %dx%d", cfg.Width, cfg.Height, tc.w, tc.h)
			}
		})
	}

	if _, _, _, err := thumbnail([]byte("%PDF-1.7")); !errors.Is(err, errUnsupportedImage) {
		t.Fatalf("not an image: got %v", err)
	}
}
