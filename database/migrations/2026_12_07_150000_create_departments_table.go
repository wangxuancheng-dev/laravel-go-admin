package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createDepartmentsTable adds the department tree, each user's department and
// each role's data scope.
func createDepartmentsTable(ctx context.Context) error {
	err := schema.Create(ctx, "departments", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("parent_id").Nullable().References("departments")
		table.String("name")
		// Path holds the ids from the root down, such as "/1/4/", so a
		// subtree is one prefix match.
		table.String("path")
		table.Integer("position").Default(0)
		table.Timestamps()

		table.Index("path")
		table.Index("parent_id", "position")
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.ForeignID("department_id").Nullable().Constrained().NullOnDelete()
		table.Index("department_id")
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "roles", func(table *schema.Blueprint) {
		table.String("data_scope").Default("all")
	})
}
