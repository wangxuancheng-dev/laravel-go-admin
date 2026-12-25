package migrations

import (
	"context"

	"go.laravel.com/schema"
	"go.laravel.com/session"

	"app/internal/schemautil"
)

func createUsersTable(ctx context.Context) error {
	err := schema.Create(ctx, "users", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("email")
		table.Timestamp("email_verified_at").Nullable()
		table.String("password")
		table.String("avatar").Nullable()
		table.String("locale").Length(16).Nullable()
		table.String("theme").Length(10).Nullable()
		table.String("accent").Length(20).Nullable()
		table.String("timezone").Length(64).Nullable()
		table.Text("two_factor_secret").Nullable()
		table.Text("two_factor_recovery_codes").Nullable()
		table.Timestamp("two_factor_confirmed_at").Nullable()
		table.String("provider").Nullable()
		table.String("provider_id").Nullable()
		table.Integer("session_version").Default(0)
		table.Timestamp("last_active_at").Nullable()
		table.Timestamp("disabled_at").Nullable()
		table.RememberToken()
		table.Timestamps()
		table.SoftDeletes()

		table.Index("deleted_at", "id")
		table.Index("name")
		table.Index("last_active_at")
		table.Index("disabled_at")
	})
	if err != nil {
		return err
	}
	// Email stays unique in the trash so admins restore instead of recreating.
	if err := schemautil.Unique(ctx, "users_email_unique", "users", "email"); err != nil {
		return err
	}
	if err := schemautil.UniqueAmongActive(ctx, "users_provider_provider_id_unique", "users", "provider", "provider_id"); err != nil {
		return err
	}

	return session.CreateTable(ctx)
}
