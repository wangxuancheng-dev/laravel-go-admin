package media

import (
	"bytes"
	"encoding/binary"
)

// stripMetadata removes camera metadata (EXIF, XMP, IPTC, text chunks) from
// a JPEG, PNG or WebP without re-encoding it, since such metadata often holds
// where a photo was taken. A JPEG keeps its orientation so it still displays
// upright. Anything it can't parse is returned unchanged.
func stripMetadata(data []byte, mime string) []byte {
	if strip, ok := metadataStrippers[mime]; ok {
		return strip(data)
	}
	return data
}

var metadataStrippers = map[string]func([]byte) []byte{
	"image/jpeg": stripJPEG,
	"image/png":  stripPNG,
	"image/webp": stripWebP,
}

// hasStrippableMetadata reports whether stripMetadata can change a file of mime.
func hasStrippableMetadata(mime string) bool {
	_, ok := metadataStrippers[mime]
	return ok
}

var (
	exifHeader        = []byte("Exif\x00\x00")
	xmpHeader         = []byte("http://ns.adobe.com/xap/1.0/\x00")
	xmpExtendedHeader = []byte("http://ns.adobe.com/xmp/extension/\x00")
)

func stripJPEG(data []byte) []byte {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return data
	}
	out := make([]byte, 0, len(data))
	out = append(out, 0xFF, 0xD8)
	i := 2
	for i+4 <= len(data) {
		if data[i] != 0xFF {
			return data
		}
		marker := data[i+1]
		if marker == 0xFF { // fill byte
			i++
			continue
		}
		if marker == 0xDA { // start of scan: the image data follows
			return append(out, data[i:]...)
		}
		length := int(binary.BigEndian.Uint16(data[i+2 : i+4]))
		end := i + 2 + length
		if length < 2 || end > len(data) {
			return data
		}
		payload := data[i+4 : end]
		switch {
		case marker == 0xE1 && bytes.HasPrefix(payload, exifHeader):
			if o := jpegOrientation(payload[len(exifHeader):]); o > 1 {
				out = append(out, orientationSegment(o)...)
			}
		case marker == 0xE1 && (bytes.HasPrefix(payload, xmpHeader) || bytes.HasPrefix(payload, xmpExtendedHeader)):
		case marker == 0xED: // Photoshop IPTC
		case marker == 0xFE: // comment
		default:
			out = append(out, data[i:end]...)
		}
		i = end
	}
	return data
}

// imageOrientation is a JPEG's EXIF orientation, or 0 when it has none.
func imageOrientation(data []byte) uint16 {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 0
	}
	for i := 2; i+4 <= len(data) && data[i] == 0xFF; {
		marker := data[i+1]
		if marker == 0xDA {
			return 0
		}
		end := i + 2 + int(binary.BigEndian.Uint16(data[i+2:i+4]))
		if end > len(data) || end <= i+3 {
			return 0
		}
		if payload := data[i+4 : end]; marker == 0xE1 && bytes.HasPrefix(payload, exifHeader) {
			return jpegOrientation(payload[len(exifHeader):])
		}
		i = end
	}
	return 0
}

// jpegOrientation reads the orientation tag from IFD0 of a TIFF block.
func jpegOrientation(tiff []byte) uint16 {
	if len(tiff) < 8 {
		return 0
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 0
	}
	ifd := int(order.Uint32(tiff[4:8]))
	if ifd+2 > len(tiff) {
		return 0
	}
	count := int(order.Uint16(tiff[ifd:]))
	for n := range count {
		entry := ifd + 2 + n*12
		if entry+12 > len(tiff) {
			return 0
		}
		if order.Uint16(tiff[entry:]) == 0x0112 {
			return order.Uint16(tiff[entry+8:])
		}
	}
	return 0
}

// orientationSegment is an APP1 EXIF segment holding only the orientation.
func orientationSegment(orientation uint16) []byte {
	tiff := []byte{
		'M', 'M', 0x00, 0x2A, 0x00, 0x00, 0x00, 0x08, // header, IFD0 at 8
		0x00, 0x01, // one entry
		0x01, 0x12, 0x00, 0x03, 0x00, 0x00, 0x00, 0x01, // orientation, SHORT, 1
		byte(orientation >> 8), byte(orientation), 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, // no next IFD
	}
	payload := append(append([]byte{}, exifHeader...), tiff...)
	segment := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(segment[2:], uint16(len(payload)+2))
	return append(segment, payload...)
}

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

func stripPNG(data []byte) []byte {
	if !bytes.HasPrefix(data, pngSignature) {
		return data
	}
	out := append(make([]byte, 0, len(data)), pngSignature...)
	i := len(pngSignature)
	for i+12 <= len(data) {
		length := int(binary.BigEndian.Uint32(data[i:]))
		end := i + 12 + length
		if length < 0 || end > len(data) {
			return data
		}
		switch string(data[i+4 : i+8]) {
		case "eXIf", "tEXt", "zTXt", "iTXt":
		default:
			out = append(out, data[i:end]...)
		}
		i = end
	}
	if i != len(data) {
		return data
	}
	return out
}

func stripWebP(data []byte) []byte {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return data
	}
	out := append(make([]byte, 0, len(data)), data[:12]...)
	i := 12
	vp8x := -1
	for i+8 <= len(data) {
		size := int(binary.LittleEndian.Uint32(data[i+4:]))
		end := i + 8 + size + size%2
		if end > len(data) {
			return data
		}
		switch string(data[i : i+4]) {
		case "EXIF", "XMP ":
		default:
			if string(data[i:i+4]) == "VP8X" {
				vp8x = len(out)
			}
			out = append(out, data[i:end]...)
		}
		i = end
	}
	if i != len(data) {
		return data
	}
	if vp8x >= 0 && vp8x+8 < len(out) {
		out[vp8x+8] &^= 0x04 | 0x08 // XMP and EXIF flags
	}
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8))
	return out
}
