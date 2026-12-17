package tenancy

import (
	"context"
	"path/filepath"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
)

// Config holds host-resolution and storage settings.
type Config struct {
	Enabled      bool
	PlatformHost string
	BaseDomain   string
	// Storage holds tenant SQLite databases (and local backups); empty means the app's storage directory.
	Storage string
	// MaxConnections caps each tenant database's connection pool.
	MaxConnections int

	// BackupDisk names the filesystem disk for backups, such as s3; empty
	// means a local directory, backups/ in Storage.
	BackupDisk string
	// BackupDaily queues a backup of every ready tenant once a day.
	BackupDaily bool
	// BackupEncrypt stores backup payloads with the app crypt key (.enc suffix).
	BackupEncrypt bool

	// ScheduleShards is how many pieces EnqueueTenantSchedule splits ready
	// tenants into (id % shards). 1 disables sharding.
	ScheduleShards int
}

// ConfigFromEnv reads TENANCY_* and PLATFORM_HOST. Tenancy stays off unless
// TENANCY_ENABLED=true, so single-database local development is the default.
func ConfigFromEnv(env *config.Env) Config {
	return Config{
		Enabled:        env.Bool("TENANCY_ENABLED", false),
		PlatformHost:   strings.ToLower(strings.TrimSpace(env.String("PLATFORM_HOST", ""))),
		BaseDomain:     strings.TrimPrefix(strings.ToLower(strings.TrimSpace(env.String("TENANCY_BASE_DOMAIN", ""))), "."),
		Storage:        env.String("TENANCY_STORAGE", ""),
		MaxConnections: env.Int("TENANCY_DB_MAX_CONNECTIONS", 5),
		BackupDisk:     env.String("TENANT_BACKUP_DISK", ""),
		BackupDaily:    env.Bool("TENANT_BACKUP_DAILY", false),
		BackupEncrypt:  env.Bool("TENANT_BACKUP_ENCRYPT", false),
		ScheduleShards: env.Int("TENANT_SCHEDULE_SHARDS", 8),
	}
}

// Runtime is what tenancy needs from the application's services.
type Runtime interface {
	TenancyConfig() Config
	TenantPool() *Pool
}

func ConfigFrom(ctx context.Context) Config {
	return laravel.ServicesOf[Runtime](ctx).TenancyConfig()
}

func PoolFrom(ctx context.Context) *Pool {
	return laravel.ServicesOf[Runtime](ctx).TenantPool()
}

func Enabled(ctx context.Context) bool {
	return ConfigFrom(ctx).Enabled
}

// StoragePath joins elem onto the tenant storage directory.
func StoragePath(ctx context.Context, elem ...string) string {
	if dir := ConfigFrom(ctx).Storage; dir != "" {
		return filepath.Join(append([]string{dir}, elem...)...)
	}
	return config.From(ctx).App.StoragePath(elem...)
}
