package tenancy

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/storage"

	"app/internal/safeurl"
	"app/models"
)

// StorageConfig is the S3-compatible disk settings for a tenant.
type StorageConfig struct {
	Endpoint  string `json:"endpoint"`
	Region    string `json:"region"`
	Bucket    string `json:"bucket"`
	AccessKey string `json:"access_key"`
	SecretKey string `json:"secret_key"`
	URL       string `json:"url"`
	PathStyle bool   `json:"path_style"`
}

// StorageSummary is a secret-free view for the platform console.
type StorageSummary struct {
	Configured bool   `json:"configured"`
	Endpoint   string `json:"endpoint"`
	Region     string `json:"region"`
	Bucket     string `json:"bucket"`
	URL        string `json:"url"`
	PathStyle  bool   `json:"path_style"`
}

type tenantDiskCache struct {
	plain string
	disk  *storage.Disk
}

var tenantDisks sync.Map // int64 tenant ID → tenantDiskCache

// InvalidateTenantDisk drops a cached built disk after storage config changes.
func InvalidateTenantDisk(tenantID int64) {
	tenantDisks.Delete(tenantID)
}

// ParseStorageConfig unmarshals a tenant's storage_config plaintext JSON.
func ParseStorageConfig(raw string) (StorageConfig, error) {
	if strings.TrimSpace(raw) == "" {
		return StorageConfig{}, nil
	}
	var cfg StorageConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return StorageConfig{}, fmt.Errorf("tenancy: storage config: %w", err)
	}
	return cfg, nil
}

// EncryptStorageConfig marshals cfg for tenants.storage_config (Encrypted on write).
func EncryptStorageConfig(cfg StorageConfig) (crypt.Encrypted[string], error) {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return crypt.Encrypted[string]{}, err
	}
	return crypt.NewEncrypted(string(raw)), nil
}

// NormalizeStorageConfig trims fields and turns path-style on when an endpoint
// is set and the caller left path_style false only if they explicitly disabled
// it—callers pass the form's PathStyle as-is after defaulting.
func NormalizeStorageConfig(cfg StorageConfig) StorageConfig {
	cfg.Endpoint = strings.TrimSpace(cfg.Endpoint)
	cfg.Region = strings.TrimSpace(cfg.Region)
	cfg.Bucket = strings.TrimSpace(cfg.Bucket)
	cfg.AccessKey = strings.TrimSpace(cfg.AccessKey)
	cfg.SecretKey = strings.TrimSpace(cfg.SecretKey)
	cfg.URL = strings.TrimSpace(cfg.URL)
	return cfg
}

// StorageConfigured reports whether the tenant row has a non-empty config blob.
func StorageConfigured(tenant models.Tenant) bool {
	return tenant.StorageConfig != nil && strings.TrimSpace(tenant.StorageConfig.Value) != ""
}

// SummaryForTenant returns a masked summary for Inertia (never includes keys).
func SummaryForTenant(ctx context.Context, tenant models.Tenant) (StorageSummary, error) {
	if !StorageConfigured(tenant) {
		return StorageSummary{}, nil
	}
	cfg, err := ParseStorageConfig(tenant.StorageConfig.Value)
	if err != nil {
		return StorageSummary{}, err
	}
	return StorageSummary{
		Configured: true,
		Endpoint:   cfg.Endpoint,
		Region:     cfg.Region,
		Bucket:     cfg.Bucket,
		URL:        cfg.URL,
		PathStyle:  cfg.PathStyle,
	}, nil
}

// BuildStorageDisk opens an on-demand S3 disk from cfg (MinIO / R2 / AWS).
// Endpoint "local:<root>" builds a LocalDisk only when APP_ENV is testing.
func BuildStorageDisk(ctx context.Context, cfg StorageConfig) (*storage.Disk, error) {
	cfg = NormalizeStorageConfig(cfg)
	if root, ok := strings.CutPrefix(cfg.Endpoint, "local:"); ok {
		if app := config.From(ctx); app == nil || app.App.Env != config.Testing {
			return nil, fmt.Errorf("tenancy: local: storage endpoints are only allowed in testing")
		}
		root = strings.TrimSpace(root)
		if root == "" {
			return nil, fmt.Errorf("tenancy: local storage needs a root directory")
		}
		return storage.Build(ctx, config.LocalDisk{Root: root})
	}
	if cfg.Bucket == "" || cfg.AccessKey == "" || cfg.SecretKey == "" {
		return nil, fmt.Errorf("tenancy: storage needs bucket, access key, and secret key")
	}
	if cfg.Endpoint != "" {
		if err := safeurl.CheckObjectStore(cfg.Endpoint); err != nil {
			return nil, fmt.Errorf("tenancy: storage endpoint: %w", err)
		}
	}
	return storage.Build(ctx, config.S3Disk{
		Bucket:    cfg.Bucket,
		Region:    cfg.Region,
		Endpoint:  cfg.Endpoint,
		PathStyle: cfg.PathStyle,
		URL:       cfg.URL,
		Credentials: config.AWSCredentials{
			AccessKeyID:     cfg.AccessKey,
			SecretAccessKey: cfg.SecretKey,
		},
	})
}

func tenantStorageDisk(ctx context.Context) (*storage.Disk, bool, error) {
	state := From(ctx)
	if state.Tenant == nil || !StorageConfigured(*state.Tenant) {
		return nil, false, nil
	}
	plain := state.Tenant.StorageConfig.Value
	if cached, ok := tenantDisks.Load(state.Tenant.ID); ok {
		entry := cached.(tenantDiskCache)
		if entry.plain == plain && entry.disk != nil {
			return entry.disk, true, nil
		}
	}
	cfg, err := ParseStorageConfig(plain)
	if err != nil {
		return nil, false, err
	}
	disk, err := BuildStorageDisk(ctx, cfg)
	if err != nil {
		return nil, false, err
	}
	tenantDisks.Store(state.Tenant.ID, tenantDiskCache{plain: plain, disk: disk})
	return disk, true, nil
}

// DiskForTenant builds (or returns a cached) disk for a platform-loaded tenant
// row outside a tenant-bound request (probe, migrate).
func DiskForTenant(ctx context.Context, tenant models.Tenant) (*storage.Disk, error) {
	if !StorageConfigured(tenant) {
		return nil, fmt.Errorf("tenancy: tenant %s has no storage config", tenant.Code)
	}
	plain := tenant.StorageConfig.Value
	if cached, ok := tenantDisks.Load(tenant.ID); ok {
		entry := cached.(tenantDiskCache)
		if entry.plain == plain && entry.disk != nil {
			return entry.disk, nil
		}
	}
	cfg, err := ParseStorageConfig(plain)
	if err != nil {
		return nil, err
	}
	disk, err := BuildStorageDisk(ctx, cfg)
	if err != nil {
		return nil, err
	}
	tenantDisks.Store(tenant.ID, tenantDiskCache{plain: plain, disk: disk})
	return disk, nil
}

// ProbeKey is the relative path used to verify read/write on a candidate disk.
func ProbeKey(tenantID int64) string {
	return "tenants/" + strconv.FormatInt(tenantID, 10) + "/.storage-probe"
}
