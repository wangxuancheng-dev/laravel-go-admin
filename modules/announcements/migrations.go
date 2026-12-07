package announcements

import (
	"context"

	"go.laravel.com/schema"

	"app/internal/schemautil"
)

func createAnnouncementsTable(ctx context.Context) error {
	err := schema.Create(ctx, "announcements", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("author_id").Nullable().References("users").NullOnDelete()
		table.ForeignID("platform_id").Nullable()
		table.String("title")
		table.Text("body")
		table.Timestamp("pinned_at").Nullable()
		table.Timestamp("published_at").Nullable()
		table.Timestamps()
		table.SoftDeletes()

		table.Unique("platform_id")
		table.Index("author_id")
		table.Index("deleted_at", "published_at")
	})
	if err != nil {
		return err
	}
	return schemautil.SearchIndex(ctx, "announcements", "title")
}

func createAnnouncementReadsTable(ctx context.Context) error {
	return schema.Create(ctx, "announcement_reads", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("announcement_id").Constrained().CascadeOnDelete()
		table.Timestamp("read_at")

		table.Unique("user_id", "announcement_id")
		table.Index("announcement_id")
	})
}

func createPlatformAnnouncementsTable(ctx context.Context) error {
	return schema.Create(ctx, "platform_announcements", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("author_id").Nullable().References("users").NullOnDelete()
		table.String("title")
		table.Text("body")
		table.Timestamp("pinned_at").Nullable()
		table.Timestamp("published_at").Nullable()
		table.Timestamps()
		table.SoftDeletes()

		table.Index("author_id")
		table.Index("deleted_at", "published_at")
	})
}
