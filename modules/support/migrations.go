package support

import (
	"context"

	"go.laravel.com/schema"
)

// ForeignID adds no index, and Postgres doesn't make one for a foreign key
// either, so each key column a query or a cascade looks up gets its own.

func createConversationsTable(ctx context.Context) error {
	return schema.Create(ctx, "support_conversations", func(table *schema.Blueprint) {
		table.ID()
		table.String("visitor_name")
		table.String("visitor_email")
		table.String("visitor_language")
		// Where the visitor wrote from, for the desk's visitor panel.
		table.String("visitor_ip").Nullable()
		table.Text("visitor_agent").Nullable()
		table.Text("visitor_page").Nullable()
		table.ForeignID("agent_id").Nullable().References("users").NullOnDelete()
		// On the platform, a chat a tenant's user started from their console:
		// the tenant, and the user's id in its database. In a tenant's database,
		// requester_id is the signed-in member who started it.
		table.BigInteger("tenant_id").Nullable()
		table.BigInteger("requester_id").Nullable()
		table.String("status")
		table.String("tag").Nullable()
		table.Timestamp("last_message_at").Nullable()
		table.Timestamp("assigned_at").Nullable()
		table.Timestamp("awaiting_since").Nullable()
		table.Timestamp("first_response_at").Nullable()
		table.Timestamp("closed_at").Nullable()
		table.Timestamp("visitor_read_at").Nullable()
		table.Timestamp("agent_read_at").Nullable()
		table.Integer("rating").Nullable()
		table.Text("rating_comment").Nullable()
		table.Timestamp("rated_at").Nullable()
		table.Timestamps()

		// Open chats and history by latest message; an agent's own chats;
		// a requester's chats; ended chats whose files are due to go; stats.
		table.Index("status", "last_message_at")
		table.Index("agent_id", "status")
		table.Index("tenant_id", "requester_id")
		table.Index("status", "closed_at")
		table.Index("created_at")
	})
}

func createMessagesTable(ctx context.Context) error {
	return schema.Create(ctx, "support_messages", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("conversation_id").References("support_conversations").CascadeOnDelete()
		table.String("sender")
		table.ForeignID("user_id").Nullable().References("users").NullOnDelete()
		table.Text("body")
		// The earlier message of the chat this one quotes.
		table.ForeignID("reply_to_id").Nullable().References("support_messages").NullOnDelete()
		// A file on the private disk; its name is the sender's, its type
		// detected from its bytes. The body may then be empty.
		table.String("attachment_path").Nullable()
		table.Text("attachment_name").Nullable()
		table.String("attachment_type").Nullable()
		table.Timestamp("edited_at").Nullable()
		table.Timestamp("recalled_at").Nullable()
		table.Timestamps()

		table.Index("conversation_id", "id")
		table.Index("user_id")
		table.Index("reply_to_id")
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

// createMessageEditsTable keeps the words a message had before each edit
// and before a recall, for agents.
func createMessageEditsTable(ctx context.Context) error {
	return schema.Create(ctx, "support_message_edits", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("message_id").References("support_messages").CascadeOnDelete()
		table.Text("body")
		table.Timestamps()

		table.Index("message_id")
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

func createMessageHidesTable(ctx context.Context) error {
	return schema.Create(ctx, "support_message_hides", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("message_id").References("support_messages").CascadeOnDelete()
		table.String("reader")
		table.Timestamps()

		table.Unique("message_id", "reader")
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
		table.Index("user_id")
	})
}
