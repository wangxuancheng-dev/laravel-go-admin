package schemautil

import (
	"context"

	"go.laravel.com/schema"
)

// EnsureIndexes creates each index on table when it is missing (by column list).
func EnsureIndexes(ctx context.Context, table string, indexes ...[]string) error {
	for _, cols := range indexes {
		ok, err := schema.HasIndex(ctx, table, cols...)
		if err != nil {
			return err
		}
		if ok {
			continue
		}
		if err := schema.Alter(ctx, table, func(blueprint *schema.Blueprint) {
			blueprint.Index(cols...)
		}); err != nil {
			return err
		}
	}
	return nil
}
