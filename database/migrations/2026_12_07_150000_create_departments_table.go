package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createDepartmentsTable adds the department tree and each user's department.
// users.department_id stays here (not in create_users) so the FK can reference
// departments after that table exists. roles.data_scope lives on create_roles.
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

	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.ForeignID("department_id").Nullable().Constrained().NullOnDelete()
		table.Index("department_id")
	})
}
