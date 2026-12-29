package appbuilds

import (
	"context"

	"go.laravel.com/schema"
)

func createMemberAppsTable(ctx context.Context) error {
	return schema.Create(ctx, "member_apps", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("tenant_id").Unique().Constrained().CascadeOnDelete()
		table.String("name")
		table.String("app_id").Unique()
		table.String("version")
		table.String("jpush_app_key").Default("")
		table.Text("google_services").Nullable()
		table.Integer("last_build").Default(0)
		table.Text("keystore").Nullable()
		table.Text("keystore_password").Nullable()
		table.Timestamps()
	})
}

func createAppBuildsTable(ctx context.Context) error {
	return schema.Create(ctx, "app_builds", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("member_app_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.String("target")
		table.String("version")
		table.Integer("build")
		// The app as it was when the build was asked for.
		table.Text("config")
		table.String("status")
		table.Text("error").Nullable()
		table.String("path").Nullable()
		table.BigInteger("size").Default(0)
		table.Timestamp("started_at").Nullable()
		table.Timestamp("finished_at").Nullable()
		table.Timestamps()

		table.Unique("member_app_id", "build")
		table.Index("status", "id")
		table.Index("user_id")
	})
}

// The app of a site with tenancy off belongs to no tenant.
func makeMemberAppsTenantNullable(ctx context.Context) error {
	return schema.Alter(ctx, "member_apps", func(table *schema.Blueprint) {
		table.ForeignID("tenant_id").Nullable().Change()
	})
}
