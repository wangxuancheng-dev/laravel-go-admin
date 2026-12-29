package support

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/tenancy"
	"app/modules/members"
)

func init() {
	members.OnClose(eraseMember)
}

// eraseMember deletes the chats of a member who deletes their account, and the
// files in them.
func eraseMember(ctx context.Context, m members.Member) error {
	chats, err := model.Query[Conversation]().WhereEq("requester_id", m.ID).WhereNull("tenant_id").Pluck[int64](ctx, "id")
	if err != nil || len(chats) == 0 {
		return err
	}
	files, err := model.Query[Message]().WhereIn("conversation_id", chats).WhereNotNull("attachment_path").Pluck[string](ctx, "attachment_path")
	if err != nil {
		return err
	}
	if _, err := model.Query[Conversation]().WhereIn("id", chats).Delete(ctx); err != nil {
		return err
	}
	return db.AfterCommit(ctx, func(ctx context.Context) error {
		for _, path := range files {
			if err := tenancy.PrivateDisk(ctx).Delete(ctx, path); err != nil {
				laravel.Report(ctx, err)
			}
		}
		return nil
	})
}
