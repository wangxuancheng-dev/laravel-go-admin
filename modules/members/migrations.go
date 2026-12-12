package members

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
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
		table.Timestamp("email_verified_at").Nullable()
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

func addMemberEmailVerifiedAt(ctx context.Context) error {
	has, err := schema.HasColumn(ctx, "members", "email_verified_at")
	if err != nil {
		return err
	}
	if !has {
		if err := schema.Alter(ctx, "members", func(table *schema.Blueprint) {
			table.Timestamp("email_verified_at").Nullable()
		}); err != nil {
			return err
		}
	}
	// Admin-created sign-in accounts already had a trusted email.
	_, err = model.Query[Member]().
		Where("password", "!=", "").
		WhereNull("email_verified_at").
		Update(ctx, db.Values{"email_verified_at": time.Now().UTC()})
	return err
}
