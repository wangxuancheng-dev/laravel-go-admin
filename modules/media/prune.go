package media

import (
	"context"
	"iter"
	"path"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"app/internal/softdelete"
	"app/internal/tenancy"
)

// chunkGrace leaves incomplete uploads alone while the browser is still
// sending parts; older abandoned directories are removed by PruneAbandonedChunks.
const chunkGrace = 24 * time.Hour

// chunkGraceForTest is chunkGrace, overridable in tests.
var chunkGraceForTest = chunkGrace

// SetChunkGraceForTest overrides how old an abandoned chunk upload must be.
func SetChunkGraceForTest(d time.Duration) (restore func()) {
	old := chunkGraceForTest
	chunkGraceForTest = d
	return func() { chunkGraceForTest = old }
}

// PruneAbandonedChunks deletes incomplete media chunk upload directories that
// have not been touched within chunkGrace.
func PruneAbandonedChunks(ctx context.Context) (int, error) {
	disk := tenancy.PrivateDisk(ctx)
	rootRel := "media/chunks"
	root := tenancy.FilePath(ctx, rootRel)
	exists, err := disk.DirectoryExists(ctx, root)
	if err != nil || !exists {
		return 0, err
	}

	cutoff := date.Now(ctx).Add(-chunkGraceForTest)
	pruned := 0
	for userDir, err := range tenancy.PrivateDirectories(ctx, root) {
		if err != nil {
			return pruned, err
		}
		userRel := path.Join(rootRel, path.Base(userDir))
		userScoped := tenancy.FilePath(ctx, userRel)
		for uploadDir, err := range tenancy.PrivateDirectories(ctx, userScoped) {
			if err != nil {
				return pruned, err
			}
			uploadScoped := tenancy.FilePath(ctx, path.Join(userRel, path.Base(uploadDir)))
			fresh, err := chunkDirFresh(ctx, uploadScoped, cutoff)
			if err != nil {
				return pruned, err
			}
			if fresh {
				continue
			}
			if err := tenancy.DeletePrivateDirectory(ctx, uploadScoped); err != nil {
				return pruned, err
			}
			pruned++
		}
	}
	return pruned, nil
}

func chunkDirFresh(ctx context.Context, uploadDir string, cutoff time.Time) (bool, error) {
	for file, err := range tenancy.PrivateFiles(ctx, uploadDir) {
		if err != nil {
			return false, err
		}
		mod, err := tenancy.PrivateLastModified(ctx, file)
		if err != nil {
			continue
		}
		if mod.After(cutoff) {
			return true, nil
		}
	}
	return false, nil
}

// TrashDays is how long a file stays in trash before PurgeTrash deletes it.
const TrashDays = 30

// PurgeTrash permanently deletes files trashed more than TrashDays ago, so
// files nobody restores stop counting against the plan's storage.
func PurgeTrash(ctx context.Context) (int, error) {
	cutoff := date.Now(ctx).UTC().AddDate(0, 0, -TrashDays)
	purged := 0
	var after int64
	for {
		batch, err := model.Query[MediaFile]().
			Scope(softdelete.OnlyTrashed[MediaFile]).
			Where("deleted_at", "<", cutoff).
			Where("id", ">", after).
			OrderBy("id").
			Limit(200).
			Get(ctx)
		if err != nil || len(batch) == 0 {
			return purged, err
		}
		for _, file := range batch {
			after = file.ID
			ok, err := purge(ctx, file)
			if err != nil {
				return purged, err
			}
			if ok {
				purged++
			}
		}
	}
}

// purge permanently deletes a trashed file, its copies and its disk object.
// A file something still uses is kept, and reported as not purged.
func purge(ctx context.Context, file MediaFile) (bool, error) {
	if count, err := usageCount(ctx, file.ID); err != nil || count > 0 {
		return false, err
	}
	if err := dropDerived(ctx, file.ID); err != nil {
		return false, err
	}
	if err := softdelete.ForceDelete(ctx, &file); err != nil {
		return false, err
	}
	forgetUsedBytes(ctx)
	removeObjects(ctx, file)
	return true, nil
}

// orphanGrace leaves objects alone while the upload that wrote them may still
// be creating their row.
const orphanGrace = 24 * time.Hour

type objectStore struct {
	disk         func(context.Context) *storage.Disk
	files        func(context.Context, string) iter.Seq2[string, error]
	lastModified func(context.Context, string) (time.Time, error)
	delete       func(context.Context, string) error
}

var (
	publicObjects  = objectStore{tenancy.PublicDisk, tenancy.PublicFiles, tenancy.PublicLastModified, tenancy.DeletePublic}
	privateObjects = objectStore{tenancy.PrivateDisk, tenancy.PrivateFiles, tenancy.PrivateLastModified, tenancy.DeletePrivate}
)

// PruneOrphanObjects deletes stored media objects that no file or copy row
// names, such as those left by a crash between writing an object and its
// row. They take space without counting against storage.
func PruneOrphanObjects(ctx context.Context) (int, error) {
	cutoff := date.Now(ctx).Add(-orphanGrace)
	pruned := 0
	sweep := func(store objectStore, rel string) error {
		n, err := pruneOrphansIn(ctx, store, rel, cutoff)
		pruned += n
		return err
	}
	for _, dir := range []string{"media", "media/variants"} {
		if err := sweep(publicObjects, dir); err != nil {
			return pruned, err
		}
	}
	for _, dir := range []string{"media/private", "media/private/variants"} {
		if err := sweep(privateObjects, dir); err != nil {
			return pruned, err
		}
	}
	trash := tenancy.FilePath(ctx, "media/trash")
	if exists, err := privateObjects.disk(ctx).DirectoryExists(ctx, trash); err != nil || !exists {
		return pruned, err
	}
	for dir, err := range tenancy.PrivateDirectories(ctx, trash) {
		if err != nil {
			return pruned, err
		}
		if err := sweep(privateObjects, path.Join("media/trash", path.Base(dir))); err != nil {
			return pruned, err
		}
	}
	return pruned, nil
}

// pruneOrphansIn sweeps the files directly in rel, a media directory.
func pruneOrphansIn(ctx context.Context, store objectStore, rel string, cutoff time.Time) (int, error) {
	dir := tenancy.FilePath(ctx, rel)
	if exists, err := store.disk(ctx).DirectoryExists(ctx, dir); err != nil || !exists {
		return 0, err
	}
	var old []string
	for object, err := range store.files(ctx, dir) {
		if err != nil {
			return 0, err
		}
		modified, err := store.lastModified(ctx, object)
		if err != nil || modified.After(cutoff) {
			continue
		}
		old = append(old, object)
	}
	pruned := 0
	for batch := range slices.Chunk(old, 500) {
		known := map[string]bool{}
		files, err := model.Query[MediaFile]().WhereIn("path", batch).Get(ctx)
		if err != nil {
			return pruned, err
		}
		for _, file := range files {
			known[file.Path] = true
		}
		variants, err := model.Query[MediaVariant]().WhereIn("path", batch).Get(ctx)
		if err != nil {
			return pruned, err
		}
		for _, variant := range variants {
			known[variant.Path] = true
		}
		for _, object := range batch {
			if known[object] {
				continue
			}
			if err := store.delete(ctx, object); err != nil {
				return pruned, err
			}
			pruned++
		}
	}
	return pruned, nil
}
