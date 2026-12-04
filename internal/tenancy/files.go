package tenancy

import (
	"cmp"
	"context"
	"iter"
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

// GetPublic reads a previously stored public-disk path (already tenant-scoped).
func GetPublic(ctx context.Context, path string) ([]byte, error) {
	return PublicDisk().Get(ctx, path)
}

// GetPrivate reads a previously stored private-disk path (already tenant-scoped).
func GetPrivate(ctx context.Context, path string) ([]byte, error) {
	return PrivateDisk().Get(ctx, path)
}

// DeletePrivate removes a previously stored private-disk path (already tenant-scoped).
func DeletePrivate(ctx context.Context, path string) error {
	if path == "" {
		return nil
	}
	return PrivateDisk().Delete(ctx, path)
}

// DeletePrivateDirectory removes a previously stored private-disk directory
// (already tenant-scoped).
func DeletePrivateDirectory(ctx context.Context, path string) error {
	if path == "" {
		return nil
	}
	return PrivateDisk().DeleteDirectory(ctx, path)
}

// PrivateDirectories lists immediate child directories of an already
// tenant-scoped private-disk path.
func PrivateDirectories(ctx context.Context, path string) iter.Seq2[string, error] {
	return PrivateDisk().Directories(ctx, path)
}

// PrivateFiles lists immediate files under an already tenant-scoped
// private-disk path.
func PrivateFiles(ctx context.Context, path string) iter.Seq2[string, error] {
	return PrivateDisk().Files(ctx, path)
}

// PrivateLastModified returns the mtime of an already tenant-scoped
// private-disk path.
func PrivateLastModified(ctx context.Context, path string) (time.Time, error) {
	return PrivateDisk().LastModified(ctx, path)
}
