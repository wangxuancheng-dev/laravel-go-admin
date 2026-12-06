package media

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"go.laravel.com/model"

	"app/internal/quota"
	"app/internal/tenancy"
)

var errStorageFull = errors.New("media: plan storage is full")

// storageUsage is what the media library takes up against the plan's limit.
// Trashed files and derived copies count: they are still on disk.
type storageUsage struct {
	Used  int64 `json:"used"`
	Limit int64 `json:"limit"` // 0 means unlimited
	// OwnStorage is a tenant storing files in its own bucket, which the
	// plan doesn't limit.
	OwnStorage bool `json:"own_storage"`
}

func currentUsage(ctx context.Context) (storageUsage, error) {
	used, err := usedBytes(ctx)
	if err != nil {
		return storageUsage{}, err
	}
	tenant := tenancy.From(ctx).Tenant
	return storageUsage{
		Used:       used,
		Limit:      quota.StorageLimit(ctx),
		OwnStorage: tenant != nil && tenancy.StorageConfigured(*tenant),
	}, nil
}

// ensureRoom refuses an upload of size bytes that would go past the plan's
// storage. Copies made later (thumbnails, watermarks) aren't refused: records
// already rely on them.
func ensureRoom(ctx context.Context, size int64) error {
	usage, err := currentUsage(ctx)
	if err != nil {
		return err
	}
	if usage.Limit > 0 && usage.Used+size > usage.Limit {
		return errStorageFull
	}
	return nil
}

const usedBytesKey = "media:used-bytes"

// usedBytes sums every file and copy, which reads the whole library, so the
// total is kept for a minute and dropped whenever a file or copy is stored,
// resized or deleted (forgetUsedBytes).
func usedBytes(ctx context.Context) (int64, error) {
	store := tenancy.Cache(ctx)
	if used, ok, err := store.Get[int64](ctx, usedBytesKey); err == nil && ok {
		return used, nil
	}
	files, err := model.Query[MediaFile]().Sum[int64](ctx, "size")
	if err != nil {
		return 0, err
	}
	variants, err := model.Query[MediaVariant]().Sum[int64](ctx, "size")
	if err != nil {
		return 0, err
	}
	if err := store.Put(ctx, usedBytesKey, files+variants, time.Minute); err != nil {
		slog.WarnContext(ctx, "Caching media storage use failed.", "error", err)
	}
	return files + variants, nil
}

func forgetUsedBytes(ctx context.Context) {
	if err := tenancy.Cache(ctx).Forget(ctx, usedBytesKey); err != nil {
		slog.WarnContext(ctx, "Forgetting media storage use failed.", "error", err)
	}
}
