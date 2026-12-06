package media

import (
	"context"
	"errors"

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
	files, err := model.Query[MediaFile]().Sum[int64](ctx, "size")
	if err != nil {
		return storageUsage{}, err
	}
	variants, err := model.Query[MediaVariant]().Sum[int64](ctx, "size")
	if err != nil {
		return storageUsage{}, err
	}
	tenant := tenancy.From(ctx).Tenant
	return storageUsage{
		Used:       files + variants,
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
