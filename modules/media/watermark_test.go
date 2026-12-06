package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"testing"

	"golang.org/x/image/font/opentype"
)

func solid(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{40, 90, 160, 255})
		}
	}
	return img
}

// changedPixels counts pixels that differ clearly from want, past jpeg noise.
func changedPixels(got image.Image, want *image.RGBA) int {
	changed := 0
	for y := range want.Bounds().Dy() {
		for x := range want.Bounds().Dx() {
			r1, g1, b1, _ := got.At(x, y).RGBA()
			r2, g2, b2, _ := want.At(x, y).RGBA()
			if far(r1, r2) || far(g1, g2) || far(b1, b2) {
				changed++
			}
		}
	}
	return changed
}

func far(a, b uint32) bool {
	return max(a, b)-min(a, b) > 30<<8
}

func encoded(t *testing.T, encode func(*bytes.Buffer) error) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := encode(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestWatermarkStampsPNGAndJPEG(t *testing.T) {
	src := solid(320, 200)
	pngData := encoded(t, func(b *bytes.Buffer) error { return png.Encode(b, src) })
	jpegData := encoded(t, func(b *bytes.Buffer) error { return jpeg.Encode(b, src, nil) })

	for _, tc := range []struct {
		name, ext, mime string
		data            []byte
		tiled           bool
	}{
		{"png corner", "png", "image/png", pngData, false},
		{"png tiled", "png", "image/png", pngData, true},
		{"jpeg", "jpg", "image/jpeg", jpegData, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, ext, mime, err := watermark(tc.data, stamp{Text: "Acme", Tiled: tc.tiled, Opacity: 0.6})
			if err != nil {
				t.Fatal(err)
			}
			if ext != tc.ext || mime != tc.mime {
				t.Fatalf("got %s %s", ext, mime)
			}
			img, _, err := image.Decode(bytes.NewReader(out))
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds() != src.Bounds() {
				t.Fatalf("size changed to %v", img.Bounds())
			}
			if changedPixels(img, src) == 0 {
				t.Fatal("image was not stamped")
			}
		})
	}
}

func TestWatermarkLeavesImagesItCantStamp(t *testing.T) {
	still := encoded(t, func(b *bytes.Buffer) error { return gif.Encode(b, solid(40, 40), nil) })
	if _, ext, _, err := watermark(still, stamp{Text: "Acme", Opacity: 0.5}); err != nil || ext != "png" {
		t.Fatalf("a still gif should become a stamped png, got %q %v", ext, err)
	}

	frame := image.NewPaletted(image.Rect(0, 0, 40, 40), []color.Color{color.Black, color.White})
	animated := encoded(t, func(b *bytes.Buffer) error {
		return gif.EncodeAll(b, &gif.GIF{Image: []*image.Paletted{frame, frame}, Delay: []int{10, 10}})
	})

	huge := encoded(t, func(b *bytes.Buffer) error { return png.Encode(b, solid(1, 1)) })
	binary.BigEndian.PutUint32(huge[16:], 20000)
	binary.BigEndian.PutUint32(huge[20:], 20000)
	binary.BigEndian.PutUint32(huge[29:], crc32.ChecksumIEEE(huge[12:29]))

	pngData := encoded(t, func(b *bytes.Buffer) error { return png.Encode(b, solid(40, 40)) })

	for name, tc := range map[string]struct {
		data []byte
		text string
	}{
		"animated gif":       {animated, "Acme"},
		"decompression bomb": {huge, "Acme"},
		"not an image":       {[]byte("%PDF-1.7"), "Acme"},
		"blank text":         {pngData, "  "},
	} {
		if _, _, _, err := watermark(tc.data, stamp{Text: tc.text, Opacity: 0.5}); !errors.Is(err, errUnsupportedImage) {
			t.Errorf("%s: got %v, want errUnsupportedImage", name, err)
		}
	}
}

// Run with WATERMARK_FONT pointing at a CJK font (the Docker image sets one)
// to check that it loads, collections included, and covers Chinese text.
func TestWatermarkFontFromEnvCoversChinese(t *testing.T) {
	path := os.Getenv("WATERMARK_FONT")
	if path == "" {
		t.Skip("WATERMARK_FONT not set")
	}
	f, err := parseFontFile(path)
	if err != nil {
		t.Fatal(err)
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 24, DPI: 72})
	if err != nil {
		t.Fatal(err)
	}
	defer face.Close()
	for _, r := range "水印张三" {
		if _, ok := face.GlyphAdvance(r); !ok {
			t.Fatalf("%s has no glyph for %q", path, r)
		}
	}
}
