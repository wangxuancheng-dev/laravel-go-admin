package migrations

import (
	"context"

	"app/internal/schemautil"
)

func addUsersListIndexes(ctx context.Context) error {
	return schemautil.EnsureIndexes(ctx, "users",
		[]string{"deleted_at", "id"},
		[]string{"name"},
	)
}
