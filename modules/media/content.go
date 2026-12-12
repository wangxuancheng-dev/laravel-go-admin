package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/gabriel-vasile/mimetype"

	"go.laravel.com/web"

	"app/internal/tenancy"
)

// Uploads reach the library through files (the request's temporary upload,
// or chunks joined into one) and are streamed to the disk, so a large file
// never sits in memory whole. Only a public image is read in, to strip its
// metadata; decoding it later reads it whole anyway.

// contents is a file's bytes ready to store.
type contents struct {
	r        io.ReadSeeker
	size     int64
	checksum string
}

// prepare readies src, of type mime, to store with the given visibility:
// a public image loses its camera metadata first, which can say where it was
// taken. src is read from its start.
func prepare(src io.ReadSeeker, mime string, private bool) (contents, error) {
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return contents{}, err
	}
	if !private && hasStrippableMetadata(mime) {
		data, err := io.ReadAll(src)
		if err != nil {
			return contents{}, err
		}
		data = stripMetadata(data, mime)
		return contents{r: bytes.NewReader(data), size: int64(len(data)), checksum: checksumOf(data)}, nil
	}
	sum := sha256.New()
	size, err := io.Copy(sum, src)
	if err != nil {
		return contents{}, err
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return contents{}, err
	}
	return contents{r: src, size: size, checksum: hex.EncodeToString(sum.Sum(nil))}, nil
}

// detectType returns src's extension and MIME type from its contents, or
// errDisallowedType when the library doesn't accept it. Only the head is
// read, as content sniffing never looks further.
func detectType(src io.ReadSeeker) (extension, mime string, err error) {
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return "", "", err
	}
	detected, err := mimetype.DetectReader(src)
	if err != nil {
		return "", "", err
	}
	extension = strings.TrimPrefix(detected.Extension(), ".")
	if !slices.Contains(allowedTypes, extension) {
		return "", "", errDisallowedType
	}
	mime, _, _ = strings.Cut(detected.String(), ";")
	return extension, mime, nil
}

// openUpload opens a single-request upload and detects its type. Close the
// file when done.
func openUpload(upload *web.Upload) (*os.File, string, string, error) {
	if upload.Size > maxUploadBytes {
		return nil, "", "", errTooLarge
	}
	f, err := upload.Open()
	if err != nil {
		return nil, "", "", err
	}
	extension, mime, err := detectType(f)
	if err != nil {
		_ = f.Close()
		return nil, "", "", err
	}
	return f, extension, mime, nil
}

// moveContents streams a stored file through write, as it should be kept
// with the given visibility (a public image loses its metadata), and says
// what was written.
func moveContents(ctx context.Context, file MediaFile, private bool, write func(io.Reader) error) (contents, error) {
	open := tenancy.ReadPublicStream
	if file.Private() {
		open = tenancy.ReadPrivateStream
	}
	src, err := open(ctx, file.Path)
	if err != nil {
		return contents{}, err
	}
	defer src.Close()
	var r io.Reader = src
	if !private && hasStrippableMetadata(file.Mime) {
		raw, err := io.ReadAll(src)
		if err != nil {
			return contents{}, err
		}
		r = bytes.NewReader(stripMetadata(raw, file.Mime))
	}
	sum := sha256.New()
	counted := &byteCount{}
	if err := write(io.TeeReader(r, io.MultiWriter(sum, counted))); err != nil {
		return contents{}, err
	}
	return contents{size: counted.n, checksum: hex.EncodeToString(sum.Sum(nil))}, nil
}

type byteCount struct{ n int64 }

func (c *byteCount) Write(p []byte) (int, error) {
	c.n += int64(len(p))
	return len(p), nil
}

// removeTemp closes and deletes a temporary file.
func removeTemp(f *os.File) {
	_ = f.Close()
	_ = os.Remove(f.Name())
}
