package media

import (
	"context"
	"path"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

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

	cutoff := time.Now().Add(-chunkGraceForTest)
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
	if err := dropVariants(ctx, file.ID); err != nil {
		return false, err
	}
	if err := softdelete.ForceDelete(ctx, &file); err != nil {
		return false, err
	}
	removeObjects(ctx, file)
	return true, nil
}
