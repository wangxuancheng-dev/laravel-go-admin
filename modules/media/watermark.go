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

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

type stamp struct {
	Text    string
	Tiled   bool
	Opacity float64 // 0..1
	Logo    image.Image
	logoKey string // checksum (or id) folded into the fingerprint
}

// watermark returns data re-encoded with s drawn on it, with the extension and
// MIME type of the result, or errUnsupportedImage when the image can't take
// one. Animated gifs are left alone: stamping one frame would drop the rest.
func watermark(data []byte, s stamp) ([]byte, string, string, error) {
	if strings.TrimSpace(s.Text) == "" && s.Logo == nil {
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
	alpha := max(0.05, min(s.Opacity, 1))
	mark := preparedLogo(s.Logo, bounds, alpha)

	if text := strings.TrimSpace(s.Text); text != "" {
		drawTextStamp(canvas, text, s.Tiled, alpha)
	}
	if mark != nil {
		drawLogoStamp(canvas, mark, s.Tiled)
	}
}

func drawTextStamp(canvas *image.RGBA, text string, tiled bool, opacity float64) {
	bounds := canvas.Bounds()
	size := float64(min(bounds.Dx(), bounds.Dy())) / 24
	size = max(12, min(size, 96))
	face, err := opentype.NewFace(stampFont(), &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return
	}
	defer face.Close()
	warnMissingGlyphs(face, text)

	alpha := uint8(255 * opacity)
	drawer := &font.Drawer{Dst: canvas, Src: image.NewUniform(color.NRGBA{255, 255, 255, alpha}), Face: face}
	shadow := &font.Drawer{Dst: canvas, Src: image.NewUniform(color.NRGBA{0, 0, 0, alpha / 2}), Face: face}
	width := drawer.MeasureString(text).Ceil()
	margin := int(size)
	at := func(x, y int) {
		shadow.Dot = fixed.P(x+1, y+1)
		shadow.DrawString(text)
		drawer.Dot = fixed.P(x, y)
		drawer.DrawString(text)
	}

	if !tiled {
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

func preparedLogo(logo image.Image, bounds image.Rectangle, opacity float64) image.Image {
	if logo == nil {
		return nil
	}
	side := min(bounds.Dx(), bounds.Dy()) / 10
	side = max(24, min(side, 160))
	lb := logo.Bounds()
	if lb.Empty() {
		return nil
	}
	w, h := lb.Dx(), lb.Dy()
	if w >= h {
		h = max(1, h*side/w)
		w = side
	} else {
		w = max(1, w*side/h)
		h = side
	}
	scaled := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), logo, lb, draw.Src, nil)
	return withOpacity(scaled, opacity)
}

func withOpacity(src *image.RGBA, opacity float64) *image.RGBA {
	opacity = max(0.05, min(opacity, 1))
	out := image.NewRGBA(src.Bounds())
	for y := src.Bounds().Min.Y; y < src.Bounds().Max.Y; y++ {
		for x := src.Bounds().Min.X; x < src.Bounds().Max.X; x++ {
			r, g, b, a := src.At(x, y).RGBA()
			out.Set(x, y, color.NRGBA{
				R: uint8(r >> 8),
				G: uint8(g >> 8),
				B: uint8(b >> 8),
				A: uint8(float64(a>>8) * opacity),
			})
		}
	}
	return out
}

func drawLogoStamp(canvas *image.RGBA, logo image.Image, tiled bool) {
	bounds := canvas.Bounds()
	lb := logo.Bounds()
	w, h := lb.Dx(), lb.Dy()
	margin := max(8, min(bounds.Dx(), bounds.Dy())/40)
	place := func(x, y int) {
		r := image.Rect(x, y, x+w, y+h)
		draw.Draw(canvas, r, logo, lb.Min, draw.Over)
	}
	if !tiled {
		place(bounds.Max.X-w-margin, bounds.Max.Y-h-margin)
		return
	}
	stepX, stepY := w+margin*3, h+margin*3
	for row, y := 0, bounds.Min.Y+margin; y < bounds.Max.Y; row, y = row+1, y+stepY {
		offset := (row % 2) * stepX / 2
		for x := bounds.Min.X - offset; x < bounds.Max.X; x += stepX {
			place(x, y)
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
