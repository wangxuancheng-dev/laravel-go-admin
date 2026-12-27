package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createDepartmentsTable comes before users, which reference it.
func createDepartmentsTable(ctx context.Context) error {
	return schema.Create(ctx, "departments", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("parent_id").Nullable().References("departments").RestrictOnDelete()
		table.String("name")
		// Path holds the ids from the root down, such as "/1/4/", so a
		// subtree is one prefix match.
		table.String("path")
		table.Integer("position").Default(0)
		table.Timestamps()

		table.Index("path")
		table.Index("parent_id", "position")
	})
}
