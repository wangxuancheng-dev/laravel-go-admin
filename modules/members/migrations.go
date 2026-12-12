package members

import (
	"context"

	"go.laravel.com/schema"
)

func createMemberTable(ctx context.Context) error {
	return schema.Create(ctx, "members", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("phone").Default("")
		table.String("email").Default("")
		table.String("password").Default("")
		table.String("note").Default("")
		table.String("status").Default(StatusActive)
		table.Timestamps()

		table.Index("phone")
		table.Index("email")
		table.Index("status")
	})
}

func addMemberPassword(ctx context.Context) error {
	has, err := schema.HasColumn(ctx, "members", "password")
	if err != nil || has {
		return err
	}
	return schema.Alter(ctx, "members", func(table *schema.Blueprint) {
		table.String("password").Default("")
	})
}
