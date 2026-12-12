package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"time"

	"github.com/google/uuid"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/softdelete"
	"app/internal/tenancy"
)

const (
	// VariantWatermark is a public image's copy stamped with the tenant's watermark.
	VariantWatermark = "watermark"
	// VariantThumb is a small copy of an image for lists and pickers.
	VariantThumb = "thumb"
	// VariantMedium is a screen-sized copy of a large image, for previews and
	// for API clients that build responsive images.
	VariantMedium = "medium"
	// VariantShared is a private image's copy stamped for one share link.
	VariantShared = "shared"
)

// imageSize is a scaled copy made of every image when it is stored. The
// fingerprint changes with Box or how copies are drawn.
type imageSize struct {
	Kind        string
	Box         int
	Quality     int
	Fingerprint string
	// OnlyLarger skips images that already fit, which can use the file itself.
	OnlyLarger bool
}

// imageSizes: the thumbnail is twice the library's 48px preview and then
// some, so it stays sharp on high-density screens.
var imageSizes = []imageSize{
	{Kind: VariantThumb, Box: 192, Quality: 80, Fingerprint: "192-v2"},
	{Kind: VariantMedium, Box: mediumBox, Quality: 85, Fingerprint: "1280-v1", OnlyLarger: true},
}

const mediumBox = 1280

// MediaVariant is a copy derived from a media file. The file itself is never
// changed: the copy points back at it, and Fingerprint records what it was
// made with, so asking again with the same settings reuses it instead of
// stamping again.
type MediaVariant struct {
	ID          int64     `json:"id"`
	MediaFileID int64     `json:"media_file_id"`
	Kind        string    `json:"kind"`
	Fingerprint string    `json:"fingerprint"`
	Path        string    `json:"-"`
	Mime        string    `json:"mime"`
	Size        int64     `json:"size"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// stampVersion changes when drawing changes, so old copies aren't reused.
const stampVersion = "v2"

func (s stamp) fingerprint() string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%s|%s|%t|%.2f|%s", stampVersion, s.Text, s.Tiled, s.Opacity, s.logoKey))
	return hex.EncodeToString(sum[:8])
}

// PrepareWatermarks makes the watermarked copies of the public images body
// refers to, so a record that publishes stamped images learns of a failure
// when it is saved rather than when it is read. Copies that already exist are
// reused, so saving the same body again stamps nothing.
func PrepareWatermarks(ctx context.Context, body string) error {
	if !Protected(ctx) {
		return nil
	}
	files, err := aliveFiles(ctx, mediaRefIDs(body))
	if err != nil {
		return err
	}
	_, err = watermarkedCopies(ctx, files)
	return err
}

// watermarkedCopies returns, by file id, the copy of each public image
// stamped with the tenant's current watermark, making the missing ones. Files
// that aren't public images, or that can't be stamped, have no entry.
func watermarkedCopies(ctx context.Context, files []MediaFile) (map[int64]MediaVariant, error) {
	var wanted []MediaFile
	for _, file := range files {
		if !file.Private() && isImage(file.Mime) {
			wanted = append(wanted, file)
		}
	}
	if len(wanted) == 0 {
		return map[int64]MediaVariant{}, nil
	}

	s, err := tenantStamp(ctx)
	if err != nil {
		return nil, err
	}
	fp := s.fingerprint()
	ids := make([]int64, len(wanted))
	for i, file := range wanted {
		ids[i] = file.ID
	}
	existing, err := model.Query[MediaVariant]().
		WhereIn("media_file_id", ids).
		Where("kind", "=", VariantWatermark).
		Where("fingerprint", "=", fp).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]MediaVariant, len(wanted))
	for _, variant := range existing {
		out[variant.MediaFileID] = variant
	}
	for _, file := range wanted {
		if _, ok := out[file.ID]; ok {
			continue
		}
		variant, ok, err := makeStampedCopy(ctx, file, VariantWatermark, s, fp)
		if err != nil {
			return nil, err
		}
		if ok {
			out[file.ID] = variant
		}
	}
	return out, nil
}

// makeStampedCopy stores file stamped with s as a copy of kind; ok is false
// for an image the stamp can't be drawn on.
func makeStampedCopy(ctx context.Context, file MediaFile, kind string, s stamp, fp string) (MediaVariant, bool, error) {
	data, err := readFile(ctx, file)
	if err != nil {
		return MediaVariant{}, false, err
	}
	stamped, ext, mime, err := watermark(data, s)
	if errors.Is(err, errUnsupportedImage) {
		return MediaVariant{}, false, nil
	}
	if err != nil {
		return MediaVariant{}, false, err
	}
	variant, err := storeVariant(ctx, file, kind, fp, stamped, ext, mime)
	return variant, err == nil, err
}

// makeSizes stores the scaled copies of an image. An image that can't be
// read simply gets none, and lists show the file itself.
func makeSizes(ctx context.Context, file MediaFile, data []byte) ([]MediaVariant, error) {
	if !isImage(file.Mime) {
		return nil, nil
	}
	img, format, err := decodeImage(data)
	if errors.Is(err, errUnsupportedImage) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := model.Update(ctx, &file, db.Values{"width": img.Bounds().Dx(), "height": img.Bounds().Dy()}); err != nil {
		return nil, err
	}
	var made []MediaVariant
	for _, size := range imageSizes {
		if size.OnlyLarger && max(img.Bounds().Dx(), img.Bounds().Dy()) <= size.Box {
			continue
		}
		scaled, ext, mime, err := encodeImage(fit(img, size.Box), format, size.Quality)
		if err != nil {
			return made, err
		}
		variant, err := storeVariant(ctx, file, size.Kind, size.Fingerprint, scaled, ext, mime)
		if err != nil {
			return made, err
		}
		made = append(made, variant)
	}
	return made, nil
}

// storeVariant saves a copy next to its file: on the private disk for a
// private file, so its copies are no more reachable than it is.
func storeVariant(ctx context.Context, file MediaFile, kind, fp string, data []byte, ext, mime string) (MediaVariant, error) {
	disk, dir := tenancy.PublicDisk(ctx), "media/variants"
	if file.Private() {
		disk, dir = tenancy.PrivateDisk(ctx), "media/private/variants"
	}
	variant := MediaVariant{
		MediaFileID: file.ID,
		Kind:        kind,
		Fingerprint: fp,
		Path:        tenancy.FilePath(ctx, path.Join(dir, uuid.New().String()+"."+ext)),
		Mime:        mime,
		Size:        int64(len(data)),
	}
	if err := disk.Put(ctx, variant.Path, data); err != nil {
		return MediaVariant{}, err
	}
	if err := model.Create(ctx, &variant); err != nil {
		_ = disk.Delete(ctx, variant.Path)
		// Another request made the same copy first; the unique key kept one.
		if winner, findErr := model.Query[MediaVariant]().
			Where("media_file_id", "=", file.ID).
			Where("kind", "=", kind).
			Where("fingerprint", "=", fp).
			First(ctx); findErr == nil {
			return winner, nil
		}
		return MediaVariant{}, err
	}
	forgetUsedBytes(ctx)
	return variant, nil
}

// dropVariants deletes every copy made from a file. They can be made again,
// so trashing the file needn't keep them.
func dropVariants(ctx context.Context, fileID int64) error {
	variants, err := model.Query[MediaVariant]().Where("media_file_id", "=", fileID).Get(ctx)
	if err != nil || len(variants) == 0 {
		return err
	}
	return deleteVariants(ctx, variants)
}

// deleteVariants removes copies with their stored objects.
func deleteVariants(ctx context.Context, variants []MediaVariant) error {
	ids := make([]int64, len(variants))
	for i, variant := range variants {
		_ = tenancy.DeletePublic(ctx, variant.Path)
		_ = tenancy.DeletePrivate(ctx, variant.Path)
		ids[i] = variant.ID
	}
	_, err := model.Query[MediaVariant]().WhereIn("id", ids).Delete(ctx)
	forgetUsedBytes(ctx)
	return err
}

func readFile(ctx context.Context, file MediaFile) ([]byte, error) {
	if file.Private() {
		return tenancy.GetPrivate(ctx, file.Path)
	}
	return tenancy.GetPublic(ctx, file.Path)
}

func aliveFiles(ctx context.Context, ids []int64) ([]MediaFile, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return model.Query[MediaFile]().Scope(softdelete.Alive[MediaFile]).WhereIn("id", ids).Get(ctx)
}
