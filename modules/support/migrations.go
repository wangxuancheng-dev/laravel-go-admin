package support

import (
	"context"

	"go.laravel.com/schema"
)

func createConversationsTable(ctx context.Context) error {
	return schema.Create(ctx, "support_conversations", func(table *schema.Blueprint) {
		table.ID()
		table.String("visitor_name")
		table.String("visitor_email")
		table.String("visitor_language")
		table.ForeignID("agent_id").Nullable().References("users").NullOnDelete()
		// On the platform, a chat a tenant's user started from their console:
		// the tenant, and the user's id in its database. In a tenant's database,
		// requester_id is the signed-in member who started it.
		table.BigInteger("tenant_id").Nullable()
		table.BigInteger("requester_id").Nullable()
		table.String("status")
		table.Timestamp("last_message_at").Nullable()
		table.Timestamps()

		table.Index("status", "last_message_at")
		table.Index("agent_id")
		table.Index("tenant_id", "requester_id")
	})
}

func createMessagesTable(ctx context.Context) error {
	return schema.Create(ctx, "support_messages", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("conversation_id").References("support_conversations").CascadeOnDelete()
		table.String("sender")
		table.ForeignID("user_id").Nullable().References("users").NullOnDelete()
		table.Text("body")
		table.Timestamps()

		table.Index("conversation_id", "id")
	})
}

func createTranslationsTable(ctx context.Context) error {
	return schema.Create(ctx, "support_translations", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("message_id").References("support_messages").CascadeOnDelete()
		table.String("language")
		table.Text("body")
		table.Timestamps()

		table.Unique("message_id", "language")
	})
}

// addAttachmentColumns lets a message carry an image, on the private disk;
// its body may then be empty.
func addAttachmentColumns(ctx context.Context) error {
	return schema.Alter(ctx, "support_messages", func(table *schema.Blueprint) {
		table.String("attachment_path").Nullable()
		table.String("attachment_name").Nullable()
		table.String("attachment_type").Nullable()
	})
}

func createQuickRepliesTable(ctx context.Context) error {
	return schema.Create(ctx, "support_quick_replies", func(table *schema.Blueprint) {
		table.ID()
		table.String("title")
		table.Text("body")
		table.Timestamps()
	})
}

// addInsightColumns keeps what the desk shows about a chat and what stats
// count: the visitor's rating, when an agent first answered and when it
// ended, and where the visitor wrote from.
// addReplyToColumn lets a message quote an earlier one of its chat.
func addReplyToColumn(ctx context.Context) error {
	return schema.Alter(ctx, "support_messages", func(table *schema.Blueprint) {
		table.ForeignID("reply_to_id").Nullable().References("support_messages").NullOnDelete()
	})
}

func addRecalledAtColumn(ctx context.Context) error {
	return schema.Alter(ctx, "support_messages", func(table *schema.Blueprint) {
		table.Timestamp("recalled_at").Nullable()
	})
}

func addEditedAtColumn(ctx context.Context) error {
	return schema.Alter(ctx, "support_messages", func(table *schema.Blueprint) {
		table.Timestamp("edited_at").Nullable()
	})
}

func createMessageEditsTable(ctx context.Context) error {
	return schema.Create(ctx, "support_message_edits", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("message_id").References("support_messages").CascadeOnDelete()
		table.Text("body")
		table.Timestamps()
	})
}

func createMessageReactionsTable(ctx context.Context) error {
	return schema.Create(ctx, "support_message_reactions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("message_id").References("support_messages").CascadeOnDelete()
		table.String("reactor")
		table.String("emoji")
		table.Timestamps()

		table.Unique("message_id", "reactor")
	})
}

func createBlocksTable(ctx context.Context) error {
	return schema.Create(ctx, "support_blocks", func(table *schema.Blueprint) {
		table.ID()
		table.String("visitor_name")
		table.String("visitor_ip").Nullable()
		table.BigInteger("requester_id").Nullable()
		table.ForeignID("user_id").Nullable().References("users").NullOnDelete()
		table.Timestamps()

		table.Index("visitor_ip")
		table.Index("requester_id")
	})
}

func addReadColumns(ctx context.Context) error {
	return schema.Alter(ctx, "support_conversations", func(table *schema.Blueprint) {
		table.Timestamp("visitor_read_at").Nullable()
		table.Timestamp("agent_read_at").Nullable()
	})
}

func addAssignedAtColumn(ctx context.Context) error {
	return schema.Alter(ctx, "support_conversations", func(table *schema.Blueprint) {
		table.Timestamp("assigned_at").Nullable()
	})
}

func addAwaitingSinceColumn(ctx context.Context) error {
	return schema.Alter(ctx, "support_conversations", func(table *schema.Blueprint) {
		table.Timestamp("awaiting_since").Nullable()
	})
}

func addInsightColumns(ctx context.Context) error {
	return schema.Alter(ctx, "support_conversations", func(table *schema.Blueprint) {
		table.Integer("rating").Nullable()
		table.Text("rating_comment").Nullable()
		table.Timestamp("rated_at").Nullable()
		table.Timestamp("first_response_at").Nullable()
		table.Timestamp("closed_at").Nullable()
		table.String("visitor_ip").Nullable()
		table.String("visitor_agent").Nullable()
		table.String("visitor_page").Nullable()

		table.Index("created_at")
	})
}
