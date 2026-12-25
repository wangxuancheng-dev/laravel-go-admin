package members

import (
	"context"

	"go.laravel.com/schema"

	"app/internal/schemautil"
)

func createMemberTable(ctx context.Context) error {
	err := schema.Create(ctx, "members", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("phone").Default("")
		table.String("email").Default("")
		table.String("password").Default("")
		table.String("note").Length(500).Default("")
		table.String("status").Default(StatusActive)
		table.Timestamp("email_verified_at").Nullable()
		table.Timestamp("phone_verified_at").Nullable()
		table.String("provider").Nullable()
		table.String("provider_id").Nullable()
		table.Timestamps()

		table.Unique("provider", "provider_id")
		table.Index("phone")
		table.Index("status")
	})
	if err != nil {
		return err
	}
	// A number signs in only the member who verified it; others may have it on file.
	if err := schemautil.UniqueWhere(ctx, "members_verified_phone_unique", "members", "phone_verified_at is not null", "phone"); err != nil {
		return err
	}
	// Members that staff add may have no email.
	return schemautil.UniqueWhere(ctx, "members_email_unique", "members", "email <> ''", "email")
}
