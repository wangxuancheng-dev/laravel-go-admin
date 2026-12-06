package media

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"

	_ "image/gif"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Images are processed in pure Go so the binary stays static (CGO_ENABLED=0).
// jpeg, png, bmp, gif and webp can be read; results are jpeg for jpeg input
// and png otherwise, since Go can't encode webp. avif and anything else are
// left as they are.

// maxImagePixels keeps a decompression bomb from exhausting memory: decoding
// holds every pixel, so larger images are not processed.
const maxImagePixels = 40_000_000

var errUnsupportedImage = errors.New("media: image can't be processed")

// decodeImage reads an image, checking its size from the header first.
func decodeImage(data []byte) (image.Image, string, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width*cfg.Height > maxImagePixels {
		return nil, "", errUnsupportedImage
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", errUnsupportedImage
	}
	return img, format, nil
}

// encodeImage writes img as jpeg when it came from a jpeg and png otherwise,
// with the extension and MIME type of the result.
func encodeImage(img image.Image, format string, quality int) ([]byte, string, string, error) {
	var out bytes.Buffer
	if format == "jpeg" {
		if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: quality}); err != nil {
			return nil, "", "", err
		}
		return out.Bytes(), "jpg", "image/jpeg", nil
	}
	if err := png.Encode(&out, img); err != nil {
		return nil, "", "", err
	}
	return out.Bytes(), "png", "image/png", nil
}

// thumbSize is the longest side of a thumbnail: twice the library's 48px
// preview and then some, so it stays sharp on high-density screens.
const thumbSize = 192

// thumbnail returns a copy of an image that fits in thumbSize×thumbSize,
// keeping its proportions; images already that small keep their size.
// Animated gifs show their first frame.
func thumbnail(data []byte) ([]byte, string, string, error) {
	src, format, err := decodeImage(data)
	if err != nil {
		return nil, "", "", err
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if longest := max(w, h); longest > thumbSize {
		w, h = max(1, w*thumbSize/longest), max(1, h*thumbSize/longest)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.BiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	return encodeImage(dst, format, 80)
}
