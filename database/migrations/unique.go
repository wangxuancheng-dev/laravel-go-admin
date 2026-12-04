package migrations

import (
	"context"

	"app/internal/schemautil"
)

func uniqueAmongActive(ctx context.Context, name, table string, columns ...string) error {
	return schemautil.UniqueAmongActive(ctx, name, table, columns...)
}
