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
		table.String("note").Length(500).Default("")
		table.String("status").Default(StatusActive)
		table.Timestamp("email_verified_at").Nullable()
		table.Timestamps()

		table.Index("phone")
		table.Index("email")
		table.Index("status")
	})
}
