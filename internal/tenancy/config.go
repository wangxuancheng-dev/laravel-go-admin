package tenancy

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	laravel "go.laravel.com"
	"go.laravel.com/config"
)

// Config holds host-resolution and storage settings.
type Config struct {
	Enabled bool
	// PlatformHosts all open the platform console; links use PlatformHost, the first.
	PlatformHosts []string
	PlatformHost  string
	BaseDomain    string
	// ConsoleHosts and PublicHosts split the console from visitors' pages by
	// host while tenancy is off; a tenant's domains each carry a purpose instead.
	ConsoleHosts []string
	PublicHosts  []string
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
	platform := hostList(env.String("PLATFORM_HOST", ""))
	primary := ""
	if len(platform) > 0 {
		primary = platform[0]
	}
	return Config{
		Enabled:        env.Bool("TENANCY_ENABLED", false),
		PlatformHosts:  platform,
		PlatformHost:   primary,
		ConsoleHosts:   hostList(env.String("CONSOLE_HOSTS", "")),
		PublicHosts:    hostList(env.String("PUBLIC_HOSTS", "")),
		BaseDomain:     strings.TrimPrefix(strings.ToLower(strings.TrimSpace(env.String("TENANCY_BASE_DOMAIN", ""))), "."),
		Storage:        env.String("TENANCY_STORAGE", ""),
		MaxConnections: env.Int("TENANCY_DB_MAX_CONNECTIONS", 5),
		BackupDisk:     env.String("TENANT_BACKUP_DISK", ""),
		BackupDaily:    env.Bool("TENANT_BACKUP_DAILY", false),
		BackupEncrypt:  env.Bool("TENANT_BACKUP_ENCRYPT", false),
		ScheduleShards: env.Int("TENANT_SCHEDULE_SHARDS", 8),
	}
}

func hostList(value string) []string {
	return strings.FieldsFunc(strings.ToLower(value), func(c rune) bool { return c == ',' || unicode.IsSpace(c) })
}

// IsPlatformHost reports whether host opens the platform console.
func (c Config) IsPlatformHost(host string) bool {
	return slices.Contains(c.PlatformHosts, host)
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
