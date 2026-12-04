package media

import (
	"context"
	"time"

	"go.laravel.com/storage"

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
	disk := tenancy.PrivateDisk()
	root := tenancy.FilePath(ctx, "media/chunks")
	exists, err := disk.DirectoryExists(ctx, root)
	if err != nil || !exists {
		return 0, err
	}

	cutoff := time.Now().Add(-chunkGraceForTest)
	pruned := 0
	for userDir, err := range disk.Directories(ctx, root) {
		if err != nil {
			return pruned, err
		}
		for uploadDir, err := range disk.Directories(ctx, userDir) {
			if err != nil {
				return pruned, err
			}
			fresh, err := chunkDirFresh(ctx, disk, uploadDir, cutoff)
			if err != nil {
				return pruned, err
			}
			if fresh {
				continue
			}
			if err := disk.DeleteDirectory(ctx, uploadDir); err != nil {
				return pruned, err
			}
			pruned++
		}
	}
	return pruned, nil
}

func chunkDirFresh(ctx context.Context, disk *storage.Disk, uploadDir string, cutoff time.Time) (bool, error) {
	for file, err := range disk.Files(ctx, uploadDir) {
		if err != nil {
			return false, err
		}
		mod, err := disk.LastModified(ctx, file)
		if err != nil {
			continue
		}
		if mod.After(cutoff) {
			return true, nil
		}
	}
	return false, nil
}
