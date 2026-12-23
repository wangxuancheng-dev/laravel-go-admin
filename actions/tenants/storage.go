package tenants

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/storage"

	"app/internal/i18n"
	"app/internal/safeurl"
	"app/internal/tenancy"
	"app/models"
)

// ErrUnusableStorage means the candidate bucket can't be written or read.
var ErrUnusableStorage = errors.New("the storage bucket can't be reached")

// ErrStorageNotConfigured means migrate_storage ran without a saved config.
var ErrStorageNotConfigured = errors.New("configure tenant storage first")

// ChangeStorage saves encrypted S3 settings for a suspended tenant after a probe.
func ChangeStorage(ctx context.Context, tenant *models.Tenant, cfg tenancy.StorageConfig) error {
	if tenant.Status != models.TenantSuspended {
		return fmt.Errorf("actions: tenant %s must be suspended to change storage", tenant.Code)
	}
	cfg = tenancy.NormalizeStorageConfig(cfg)
	if err := validateStorageEndpoint(cfg.Endpoint); err != nil {
		return err
	}
	if err := ProbeStorage(ctx, tenant.ID, cfg); err != nil {
		return err
	}
	encrypted, err := tenancy.EncryptStorageConfig(cfg)
	if err != nil {
		return err
	}
	n, err := db.Table("tenants").
		Where("id", "=", tenant.ID).
		Where("status", "=", models.TenantSuspended).
		Update(tenancy.Platform(ctx), db.Values{"storage_config": encrypted})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("actions: tenant %s changed while switching storage", tenant.Code)
	}
	tenant.StorageConfig = &encrypted
	tenancy.InvalidateTenantDisk(tenant.ID)
	return nil
}

// ClearStorage removes a tenant's custom storage config so shared disks are used again.
func ClearStorage(ctx context.Context, tenant *models.Tenant) error {
	if tenant.Status != models.TenantSuspended {
		return fmt.Errorf("actions: tenant %s must be suspended to clear storage", tenant.Code)
	}
	n, err := db.Table("tenants").
		Where("id", "=", tenant.ID).
		Where("status", "=", models.TenantSuspended).
		Update(tenancy.Platform(ctx), db.Values{"storage_config": nil})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("actions: tenant %s changed while clearing storage", tenant.Code)
	}
	tenant.StorageConfig = nil
	tenancy.InvalidateTenantDisk(tenant.ID)
	return nil
}

// ProbeStorage writes, reads, and deletes a probe object on the candidate disk.
func ProbeStorage(ctx context.Context, tenantID int64, cfg tenancy.StorageConfig) error {
	cfg = tenancy.NormalizeStorageConfig(cfg)
	if err := validateStorageEndpoint(cfg.Endpoint); err != nil {
		return err
	}
	disk, err := tenancy.BuildStorageDisk(ctx, cfg)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnusableStorage, err)
	}
	key := tenancy.ProbeKey(tenantID)
	payload := []byte("ok " + date.Now(ctx).UTC().Format(time.RFC3339Nano))
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := disk.Put(ctx, key, payload); err != nil {
		return fmt.Errorf("%w: put: %w", ErrUnusableStorage, err)
	}
	got, err := disk.Get(ctx, key)
	if err != nil {
		_ = disk.Delete(ctx, key)
		return fmt.Errorf("%w: get: %w", ErrUnusableStorage, err)
	}
	if string(got) != string(payload) {
		_ = disk.Delete(ctx, key)
		return fmt.Errorf("%w: probe payload mismatch", ErrUnusableStorage)
	}
	if err := disk.Delete(ctx, key); err != nil {
		return fmt.Errorf("%w: delete: %w", ErrUnusableStorage, err)
	}
	return nil
}

// MigrateStorage copies tenants/{id}/ from the shared private and public disks
// onto the tenant's configured disk (same relative paths).
func MigrateStorage(ctx context.Context, tenant *models.Tenant) (i18n.Text, error) {
	if tenant.Status != models.TenantSuspended {
		return i18n.Text{}, fmt.Errorf("actions: tenant %s must be suspended to migrate storage", tenant.Code)
	}
	if !tenancy.StorageConfigured(*tenant) {
		return i18n.Text{}, ErrStorageNotConfigured
	}
	dest, err := tenancy.DiskForTenant(ctx, *tenant)
	if err != nil {
		return i18n.Text{}, err
	}
	prefix := path.Join("tenants", strconv.FormatInt(tenant.ID, 10))
	copied := 0
	for _, source := range []*storage.Disk{tenancy.SharedPrivateDisk(), tenancy.SharedPublicDisk()} {
		n, err := copyDiskPrefix(ctx, source, dest, prefix)
		if err != nil {
			return i18n.Text{}, err
		}
		copied += n
	}
	return i18n.Key("Copied :n object(s) under :prefix.", "n", strconv.Itoa(copied), "prefix", prefix), nil
}

func validateStorageEndpoint(endpoint string) error {
	if endpoint == "" || strings.HasPrefix(endpoint, "local:") {
		return nil
	}
	if err := safeurl.CheckObjectStore(endpoint); err != nil {
		return fmt.Errorf("%w: %w", ErrUnusableStorage, err)
	}
	return nil
}

func copyDiskPrefix(ctx context.Context, from, to *storage.Disk, prefix string) (int, error) {
	n := 0
	for file, err := range from.AllFiles(ctx, prefix) {
		if err != nil {
			return n, err
		}
		if err := from.CopyToDisk(ctx, file, to, file); err != nil {
			return n, fmt.Errorf("copy %s: %w", file, err)
		}
		n++
	}
	return n, nil
}
