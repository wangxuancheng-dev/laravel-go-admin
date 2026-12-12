package tenancy

import (
	"cmp"
	"context"
	"iter"
	"log/slog"
	"os"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/storage"
)

// SharedPrivateDisk and SharedPublicDisk are the process-wide disks from env,
// used when a tenant has no storage_config and when migrate_storage copies
// objects off the shared disks onto a tenant bucket.
func SharedPrivateDisk() *storage.Disk {
	return storage.Use(SharedPrivateDiskName())
}

func SharedPrivateDiskName() string {
	return cmp.Or(strings.TrimSpace(os.Getenv("FILES_DISK")), "local")
}

func SharedPublicDisk() *storage.Disk {
	return storage.Use(cmp.Or(strings.TrimSpace(os.Getenv("PUBLIC_FILES_DISK")), "public"))
}

// PrivateDisk holds imports, exports and upload chunks; PublicDisk holds
// avatars and media. With a tenant storage_config they both use that S3 disk;
// otherwise they use SharedPrivateDisk / SharedPublicDisk. If the tenant is
// configured but the disk cannot be opened, ops fail closed (no shared fallback).
func PrivateDisk(ctx context.Context) *storage.Disk {
	return resolveTenantOrShared(ctx, SharedPrivateDisk)
}

func PublicDisk(ctx context.Context) *storage.Disk {
	return resolveTenantOrShared(ctx, SharedPublicDisk)
}

func resolveTenantOrShared(ctx context.Context, shared func() *storage.Disk) *storage.Disk {
	disk, ok, err := tenantStorageDisk(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Tenant storage disk failed; refusing shared fallback.", "error", err)
		return unavailableTenantDisk(ctx)
	}
	if ok {
		return disk
	}
	return shared()
}

// unavailableTenantDisk returns a disk whose operations error, so a broken
// storage_config never silently writes to the shared disks.
func unavailableTenantDisk(ctx context.Context) *storage.Disk {
	disk, err := storage.Build(ctx, config.S3Disk{})
	if err != nil {
		panic("tenancy: unavailable tenant disk: " + err.Error())
	}
	return disk
}

// PublicURL returns a browser URL for a tenant-scoped path on the public disk.
func PublicURL(ctx context.Context, path string) string {
	if path == "" {
		return ""
	}
	disk := PublicDisk(ctx)
	if link, err := disk.URL(ctx, path); err == nil && link != "" {
		return link
	}
	if link, err := disk.TemporaryURL(ctx, path, 24*time.Hour); err == nil {
		return link
	}
	return ""
}

// DeletePublic removes a previously stored public-disk path (already tenant-scoped).
func DeletePublic(ctx context.Context, path string) error {
	if path == "" {
		return nil
	}
	return PublicDisk(ctx).Delete(ctx, path)
}

// GetPublic reads a previously stored public-disk path (already tenant-scoped).
func GetPublic(ctx context.Context, path string) ([]byte, error) {
	return PublicDisk(ctx).Get(ctx, path)
}

// ReadPublicStream opens a previously stored public-disk path (already
// tenant-scoped) for streaming. Close it when done.
func ReadPublicStream(ctx context.Context, path string) (*storage.File, error) {
	return PublicDisk(ctx).ReadStream(ctx, path)
}

// ReadPrivateStream opens a previously stored private-disk path (already
// tenant-scoped) for streaming. Close it when done.
func ReadPrivateStream(ctx context.Context, path string) (*storage.File, error) {
	return PrivateDisk(ctx).ReadStream(ctx, path)
}

// GetPrivate reads a previously stored private-disk path (already tenant-scoped).
func GetPrivate(ctx context.Context, path string) ([]byte, error) {
	return PrivateDisk(ctx).Get(ctx, path)
}

// DeletePrivate removes a previously stored private-disk path (already tenant-scoped).
func DeletePrivate(ctx context.Context, path string) error {
	if path == "" {
		return nil
	}
	return PrivateDisk(ctx).Delete(ctx, path)
}

// DeletePrivateDirectory removes a previously stored private-disk directory
// (already tenant-scoped).
func DeletePrivateDirectory(ctx context.Context, path string) error {
	if path == "" {
		return nil
	}
	return PrivateDisk(ctx).DeleteDirectory(ctx, path)
}

// PrivateDirectories lists immediate child directories of an already
// tenant-scoped private-disk path.
func PrivateDirectories(ctx context.Context, path string) iter.Seq2[string, error] {
	return PrivateDisk(ctx).Directories(ctx, path)
}

// PrivateFiles lists immediate files under an already tenant-scoped
// private-disk path.
func PrivateFiles(ctx context.Context, path string) iter.Seq2[string, error] {
	return PrivateDisk(ctx).Files(ctx, path)
}

// PrivateLastModified returns the mtime of an already tenant-scoped
// private-disk path.
func PrivateLastModified(ctx context.Context, path string) (time.Time, error) {
	return PrivateDisk(ctx).LastModified(ctx, path)
}

// PublicFiles lists immediate files under an already tenant-scoped
// public-disk path.
func PublicFiles(ctx context.Context, path string) iter.Seq2[string, error] {
	return PublicDisk(ctx).Files(ctx, path)
}

// PublicLastModified returns the mtime of an already tenant-scoped
// public-disk path.
func PublicLastModified(ctx context.Context, path string) (time.Time, error) {
	return PublicDisk(ctx).LastModified(ctx, path)
}
