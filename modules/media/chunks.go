package media

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path"
	"regexp"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"app/internal/tenancy"
)

// A chunked upload keeps its parts as N.part under media/chunks/{user}/{id}
// on the private disk, with the first part's details in meta.json, until the
// last part arrives and ChunkStore joins them.

// chunkMeta is what the first part said about the whole file.
type chunkMeta struct {
	Name       string `json:"name"`
	Source     string `json:"source"`
	Alt        string `json:"alt"`
	Visibility string `json:"visibility"`
	FolderID   *int64 `json:"folder_id"`
	Replaces   *int64 `json:"replaces"`
}

func metaOf(form ChunkForm) chunkMeta {
	return chunkMeta{
		Name:       form.Name,
		Source:     NormalizeSource(form.Source),
		Alt:        form.Alt,
		Visibility: form.Visibility,
		FolderID:   form.FolderID,
		Replaces:   form.Replaces,
	}
}

func saveChunkMeta(ctx context.Context, disk *storage.Disk, chunkRel string, meta chunkMeta) error {
	raw, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	metaPath := tenancy.FilePath(ctx, chunkRel+"/meta.json")
	return disk.Put(ctx, metaPath, raw)
}

// loadChunkMeta reads the first part's details, or fallback (the last
// part's) when they can't be read.
func loadChunkMeta(ctx context.Context, disk *storage.Disk, chunkRel string, fallback chunkMeta) chunkMeta {
	metaPath := tenancy.FilePath(ctx, chunkRel+"/meta.json")
	raw, err := disk.Get(ctx, metaPath)
	if err != nil {
		return fallback
	}
	var meta chunkMeta
	if json.Unmarshal(raw, &meta) != nil || meta.Name == "" {
		return fallback
	}
	return meta
}

// claimChunks lets one request join an upload's parts: two requests that
// each brought a last part would otherwise both join and store them, and one
// would fail when the other deleted the parts. release frees the claim.
func claimChunks(ctx context.Context, chunkRel string) (release func(), claimed bool, err error) {
	key := "media:joining:" + chunkRel
	store := tenancy.Cache(ctx)
	claimed, err = store.Add(ctx, key, true, 10*time.Minute)
	if err != nil || !claimed {
		return func() {}, false, err
	}
	return func() { _ = store.Forget(ctx, key) }, true, nil
}

// writeChunk streams one part to the disk.
func writeChunk(ctx context.Context, disk *storage.Disk, rel string, upload *web.Upload) error {
	f, err := upload.Open()
	if err != nil {
		return err
	}
	defer f.Close()
	partPath := tenancy.FilePath(ctx, rel)
	return disk.WriteStream(ctx, partPath, f)
}

// touchChunks keeps the upload directory fresh so the hourly prune skips
// uploads still in flight.
func touchChunks(ctx context.Context, disk *storage.Disk, chunkRel string) error {
	active := tenancy.FilePath(ctx, chunkRel+"/.active")
	return disk.Put(ctx, active, []byte(date.Now(ctx).UTC().Format(time.RFC3339)))
}

var partName = regexp.MustCompile(`^([0-9]+)\.part$`)

// chunksComplete reports whether every part of an upload of total parts has
// arrived, with one listing of its directory rather than a check per part.
func chunksComplete(ctx context.Context, disk *storage.Disk, chunkRel string, total int) (bool, error) {
	dir := tenancy.FilePath(ctx, chunkRel)
	seen := make([]bool, total)
	count := 0
	for name, err := range disk.Files(ctx, dir) {
		if err != nil {
			return false, err
		}
		m := partName.FindStringSubmatch(path.Base(name))
		if m == nil {
			continue
		}
		if i, err := strconv.Atoi(m[1]); err == nil && i < total && !seen[i] {
			seen[i] = true
			count++
		}
	}
	return count == total, nil
}

// joinChunks streams an upload's parts, in order, into a temporary file.
// Remove it with removeTemp when done.
func joinChunks(ctx context.Context, disk *storage.Disk, chunkRel string, total int) (*os.File, error) {
	out, err := os.CreateTemp("", "media-upload-*")
	if err != nil {
		return nil, err
	}
	var written int64
	for i := range total {
		part := tenancy.FilePath(ctx, chunkRel+"/"+strconv.Itoa(i)+".part")
		src, err := disk.ReadStream(ctx, part)
		if err != nil {
			removeTemp(out)
			return nil, err
		}
		n, err := io.Copy(out, io.LimitReader(src, maxUploadBytes-written+1))
		_ = src.Close()
		written += n
		if err == nil && written > maxUploadBytes {
			err = errTooLarge
		}
		if err != nil {
			removeTemp(out)
			return nil, err
		}
	}
	return out, nil
}
