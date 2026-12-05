package migrations

import (
	"context"

	"app/internal/schemautil"
)

func addTenantsListIndexes(ctx context.Context) error {
	if err := schemautil.EnsureIndexes(ctx, "tenants",
		[]string{"name"},
		[]string{"status", "id"},
		[]string{"plan", "id"},
	); err != nil {
		return err
	}
	if err := schemautil.EnsureIndexes(ctx, "tenant_domains", []string{"host"}); err != nil {
		return err
	}
	return schemautil.EnsureIndexes(ctx, "tenant_operations", []string{"tenant_code"})
}
