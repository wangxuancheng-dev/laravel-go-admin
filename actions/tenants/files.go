package tenants

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/internal/tenancy"
	"app/models"
)

// orphanGrace leaves alone a file a restore or provisioning may be about to
// point a tenant at.
const orphanGrace = 24 * time.Hour

// PruneOrphanDatabases deletes SQLite files in tenant storage that no
// tenant uses any more, such as the file a restore replaced while another
// process still held it open. It returns how many it deleted.
func PruneOrphanDatabases(ctx context.Context) (int, error) {
	dir := tenancy.StoragePath(ctx, "tenants")
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}

	tenants, err := model.Query[models.Tenant]().Get(tenancy.Platform(ctx))
	if err != nil {
		return 0, err
	}
	inUse := map[string]bool{}
	for _, tenant := range tenants {
		dsn, err := crypt.DecryptString(ctx, tenant.DatabaseURL)
		if err != nil {
			slog.WarnContext(ctx, "Skipping tenant database while pruning orphans.", "tenant", tenant.Code, "error", err)
			continue
		}
		if path, ok := sqlitePath(dsn); ok {
			inUse[absolute(path)] = true
		}
	}

	pruned := 0
	cutoff := date.Now(ctx).Add(-orphanGrace)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".sqlite" {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		info, err := entry.Info()
		if err != nil || inUse[absolute(path)] || info.ModTime().After(cutoff) {
			continue
		}
		if removeSQLite(path) == nil {
			pruned++
		}
	}
	return pruned, nil
}

func absolute(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(path)
}
