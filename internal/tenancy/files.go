package tenancy

import (
	"context"
	"time"

	"go.laravel.com/storage"
)

// PublicURL returns a browser URL for a tenant-scoped path on the public disk.
func PublicURL(ctx context.Context, path string) string {
	if path == "" {
		return ""
	}
	if link, err := storage.Use("public").URL(ctx, path); err == nil && link != "" {
		return link
	}
	if link, err := storage.Use("public").TemporaryURL(ctx, path, 24*time.Hour); err == nil {
		return link
	}
	return ""
}

// DeletePublic removes a previously stored public-disk path (already tenant-scoped).
func DeletePublic(ctx context.Context, path string) error {
	if path == "" {
		return nil
	}
	return storage.Use("public").Delete(ctx, path)
}
