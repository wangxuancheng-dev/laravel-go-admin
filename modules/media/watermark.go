package media

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"log/slog"
	"os"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

type stamp struct {
	Text    string
	Tiled   bool
	Opacity float64 // 0..1
}

// watermark returns data re-encoded with s drawn on it, with the extension and
// MIME type of the result, or errUnsupportedImage when the image can't take
// one. Animated gifs are left alone: stamping one frame would drop the rest.
func watermark(data []byte, s stamp) ([]byte, string, string, error) {
	if strings.TrimSpace(s.Text) == "" {
		return nil, "", "", errUnsupportedImage
	}
	src, format, err := decodeImage(data)
	if err != nil {
		return nil, "", "", err
	}
	if format == "gif" {
		if all, err := gif.DecodeAll(bytes.NewReader(data)); err != nil || len(all.Image) > 1 {
			return nil, "", "", errUnsupportedImage
		}
	}
	canvas := image.NewRGBA(src.Bounds())
	draw.Draw(canvas, canvas.Bounds(), src, src.Bounds().Min, draw.Src)
	drawStamp(canvas, s)
	return encodeImage(canvas, format, 90)
}

func drawStamp(canvas *image.RGBA, s stamp) {
	bounds := canvas.Bounds()
	size := float64(min(bounds.Dx(), bounds.Dy())) / 24
	size = max(12, min(size, 96))
	face, err := opentype.NewFace(stampFont(), &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return
	}
	defer face.Close()
	warnMissingGlyphs(face, s.Text)

	alpha := uint8(255 * max(0.05, min(s.Opacity, 1)))
	text := &font.Drawer{Dst: canvas, Src: image.NewUniform(color.NRGBA{255, 255, 255, alpha}), Face: face}
	shadow := &font.Drawer{Dst: canvas, Src: image.NewUniform(color.NRGBA{0, 0, 0, alpha / 2}), Face: face}
	width := text.MeasureString(s.Text).Ceil()
	margin := int(size)
	at := func(x, y int) {
		shadow.Dot = fixed.P(x+1, y+1)
		shadow.DrawString(s.Text)
		text.Dot = fixed.P(x, y)
		text.DrawString(s.Text)
	}

	if !s.Tiled {
		at(bounds.Max.X-width-margin, bounds.Max.Y-margin)
		return
	}
	stepX, stepY := width+margin*3, margin*4
	for row, y := 0, bounds.Min.Y+margin*2; y < bounds.Max.Y+margin; row, y = row+1, y+stepY {
		offset := (row % 2) * stepX / 2
		for x := bounds.Min.X - offset; x < bounds.Max.X; x += stepX {
			at(x, y)
		}
	}
}

// stampFont reads WATERMARK_FONT (a .ttf, .otf or .ttc). The built-in Go font
// has no CJK glyphs, so Chinese text needs one; the Docker image ships one.
var stampFont = sync.OnceValue(func() *opentype.Font {
	if path := strings.TrimSpace(os.Getenv("WATERMARK_FONT")); path != "" {
		if f, err := parseFontFile(path); err == nil {
			return f
		} else {
			slog.Warn("WATERMARK_FONT can't be read; using the built-in Latin font.", "path", path, "error", err)
		}
	}
	f, _ := opentype.Parse(goregular.TTF)
	return f
})

func parseFontFile(path string) (*opentype.Font, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if f, err := opentype.Parse(data); err == nil {
		return f, nil
	}
	collection, err := opentype.ParseCollection(data)
	if err != nil {
		return nil, err
	}
	return collection.Font(0)
}

var missingGlyphsOnce sync.Once

func warnMissingGlyphs(face font.Face, text string) {
	for _, r := range text {
		if _, ok := face.GlyphAdvance(r); !ok {
			missingGlyphsOnce.Do(func() {
				slog.Warn("Watermark font lacks glyphs for the watermark text; set WATERMARK_FONT to a font that covers it, such as a CJK font.")
			})
			return
		}
	}
}
