package tenancy

import (
	"cmp"
	"context"
	"os"
	"strings"
	"time"

	"go.laravel.com/storage"
)

// PrivateDisk holds imports, exports and upload chunks; PublicDisk holds
// avatars and media. They default to the framework's local and public disks,
// which live on one machine: with several web servers or queue workers, set
// FILES_DISK and PUBLIC_FILES_DISK to a disk every machine shares (such as s3),
// or a worker can't read an upload a web server received.
func PrivateDisk() *storage.Disk {
	return storage.Use(cmp.Or(strings.TrimSpace(os.Getenv("FILES_DISK")), "local"))
}

func PublicDisk() *storage.Disk {
	return storage.Use(cmp.Or(strings.TrimSpace(os.Getenv("PUBLIC_FILES_DISK")), "public"))
}

// PublicURL returns a browser URL for a tenant-scoped path on the public disk.
func PublicURL(ctx context.Context, path string) string {
	if path == "" {
		return ""
	}
	if link, err := PublicDisk().URL(ctx, path); err == nil && link != "" {
		return link
	}
	if link, err := PublicDisk().TemporaryURL(ctx, path, 24*time.Hour); err == nil {
		return link
	}
	return ""
}

// DeletePublic removes a previously stored public-disk path (already tenant-scoped).
func DeletePublic(ctx context.Context, path string) error {
	if path == "" {
		return nil
	}
	return PublicDisk().Delete(ctx, path)
}
