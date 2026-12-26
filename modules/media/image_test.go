package media

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestFitKeepsProportionsAndNeverEnlarges(t *testing.T) {
	for _, tc := range []struct {
		name      string
		w, h, box int
		wantW     int
		wantH     int
	}{
		{"wide", 640, 400, 192, 192, 120},
		{"tall", 300, 600, 192, 96, 192},
		{"small", 40, 30, 192, 40, 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := fit(solid(tc.w, tc.h), tc.box).Bounds()
			if got.Dx() != tc.wantW || got.Dy() != tc.wantH {
				t.Fatalf("got %dx%d, want %dx%d", got.Dx(), got.Dy(), tc.wantW, tc.wantH)
			}
		})
	}
}

// photoWithEXIF is a 4x2 JPEG whose left half is red, carrying EXIF with the
// given orientation and a description, an XMP packet and a comment.
func photoWithEXIF(t *testing.T, orientation uint16, secret string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for y := range 20 {
		for x := range 40 {
			c := color.RGBA{0, 0, 255, 255}
			if x < 20 {
				c = color.RGBA{255, 0, 0, 255}
			}
			img.Set(x, y, c)
		}
	}
	plain := encoded(t, func(b *bytes.Buffer) error { return jpeg.Encode(b, img, &jpeg.Options{Quality: 95}) })

	// IFD0: orientation, and an ImageDescription stored after the IFD.
	text := append([]byte(secret), 0)
	tiff := []byte{'I', 'I', 0x2A, 0, 8, 0, 0, 0, 2, 0}
	entry := func(tag, typ uint16, count, value uint32) {
		tiff = binary.LittleEndian.AppendUint16(tiff, tag)
		tiff = binary.LittleEndian.AppendUint16(tiff, typ)
		tiff = binary.LittleEndian.AppendUint32(tiff, count)
		tiff = binary.LittleEndian.AppendUint32(tiff, value)
	}
	entry(0x0112, 3, 1, uint32(orientation))
	entry(0x010E, 2, uint32(len(text)), 8+2+24+4)
	tiff = append(tiff, 0, 0, 0, 0)
	tiff = append(tiff, text...)

	segment := func(marker byte, payload []byte) []byte {
		out := []byte{0xFF, marker, 0, 0}
		binary.BigEndian.PutUint16(out[2:], uint16(len(payload)+2))
		return append(out, payload...)
	}
	out := []byte{0xFF, 0xD8}
	out = append(out, segment(0xE1, append(append([]byte{}, exifHeader...), tiff...))...)
	out = append(out, segment(0xE1, append(append([]byte{}, xmpHeader...), []byte("<x>"+secret+"</x>")...))...)
	out = append(out, segment(0xFE, []byte(secret))...)
	return append(out, plain[2:]...)
}

func TestStripMetadataKeepsOnlyTheOrientationOfAJPEG(t *testing.T) {
	data := photoWithEXIF(t, 6, "GPS 52.37N 4.89E")
	stripped := stripMetadata(data, "image/jpeg")
	if bytes.Contains(stripped, []byte("52.37N")) {
		t.Fatal("EXIF, XMP and comments are removed")
	}
	if got := imageOrientation(stripped); got != 6 {
		t.Fatalf("orientation %d, want 6", got)
	}
	if _, err := jpeg.Decode(bytes.NewReader(stripped)); err != nil {
		t.Fatalf("still a JPEG: %v", err)
	}

	upright := stripMetadata(photoWithEXIF(t, 1, "secret"), "image/jpeg")
	if imageOrientation(upright) != 0 || bytes.Contains(upright, []byte("secret")) {
		t.Fatal("an upright photo keeps no EXIF at all")
	}
}

func TestDecodeTurnsAJPEGAsItsOrientationSays(t *testing.T) {
	img, _, err := decodeImage(photoWithEXIF(t, 6, "x"))
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	if b.Dx() != 20 || b.Dy() != 40 {
		t.Fatalf("got %dx%d, want 20x40", b.Dx(), b.Dy())
	}
	// Turned 90° clockwise, the red left half ends up on top.
	if r, _, bl, _ := img.At(10, 5).RGBA(); r < bl {
		t.Fatal("the red half is on top")
	}
}

func TestStripMetadataDropsPNGTextChunks(t *testing.T) {
	data := encoded(t, func(b *bytes.Buffer) error { return png.Encode(b, solid(8, 8)) })
	chunk := func(kind string, payload []byte) []byte {
		out := binary.BigEndian.AppendUint32(nil, uint32(len(payload)))
		body := append([]byte(kind), payload...)
		out = append(out, body...)
		return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(body))
	}
	// Insert the chunks right after IHDR (signature 8 + IHDR 25 bytes).
	withText := append(append([]byte{}, data[:33]...), chunk("tEXt", []byte("Location\x00Amsterdam"))...)
	withText = append(withText, chunk("eXIf", []byte("MM\x00*Amsterdam"))...)
	withText = append(withText, data[33:]...)

	stripped := stripMetadata(withText, "image/png")
	if bytes.Contains(stripped, []byte("Amsterdam")) {
		t.Fatal("text and EXIF chunks are removed")
	}
	if !bytes.Equal(stripped, data) {
		t.Fatal("everything else is kept as it was")
	}
}

func TestStripMetadataDropsWebPMetadataChunks(t *testing.T) {
	chunk := func(kind string, payload []byte) []byte {
		out := append([]byte(kind), binary.LittleEndian.AppendUint32(nil, uint32(len(payload)))...)
		out = append(out, payload...)
		if len(payload)%2 == 1 {
			out = append(out, 0)
		}
		return out
	}
	body := []byte("WEBP")
	body = append(body, chunk("VP8X", []byte{0x0C, 0, 0, 0, 7, 0, 0, 7, 0, 0})...)
	body = append(body, chunk("VP8L", []byte("pixels"))...)
	body = append(body, chunk("EXIF", []byte("Amsterdam"))...)
	body = append(body, chunk("XMP ", []byte("<x>Amsterdam</x>"))...)
	data := append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, uint32(len(body)))...)
	data = append(data, body...)

	stripped := stripMetadata(data, "image/webp")
	if bytes.Contains(stripped, []byte("Amsterdam")) {
		t.Fatal("EXIF and XMP chunks are removed")
	}
	if got := binary.LittleEndian.Uint32(stripped[4:]); int(got) != len(stripped)-8 {
		t.Fatalf("RIFF size %d, want %d", got, len(stripped)-8)
	}
	if flags := stripped[20]; flags&0x0C != 0 {
		t.Fatalf("VP8X still flags metadata: %#x", flags)
	}
}

func TestSquareIconCentresTheLogoOnWhite(t *testing.T) {
	for _, logo := range []image.Image{solid(40, 10), solid(1000, 250), solid(10, 40)} {
		icon := squareIcon(logo, 100)
		if b := icon.Bounds(); b.Dx() != 100 || b.Dy() != 100 {
			t.Fatalf("icon is %v", b)
		}
		if got := color.RGBAModel.Convert(icon.At(5, 5)); got != (color.RGBA{255, 255, 255, 255}) {
			t.Errorf("corner = %v, want white", got)
		}
		if got := color.RGBAModel.Convert(icon.At(50, 50)); got == (color.RGBA{255, 255, 255, 255}) {
			t.Error("the logo is missing from the middle")
		}
	}
}
