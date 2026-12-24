package feature_test

import (
	"net/url"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/internal/tenancy"
	"app/models"
	"app/modules/support"
	"app/tests"
)

func TestSupportAgentsBlockAVisitorUntilLifted(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, nil)
	visitor, chat := visit(t, client, "Ann", "Spam")

	as.Post(desk(chat)+"/block", nil).AssertRedirect(desk(chat))
	client.AssertDatabaseHas("support_conversations", db.Values{"id": chat.ID, "status": support.StatusClosed})
	start := url.Values{"name": {"Ann"}, "language": {"en"}, "body": {"Again"}}
	visitor.Post("/support", start).AssertInvalid("body")

	block, err := model.Query[support.Block]().First(client.Context())
	if err != nil || block.VisitorIP == nil {
		t.Fatalf("block=%+v err=%v", block, err)
	}
	if section, ok := tests.FindSection(as.Get("/settings").AssertOK(), "support"); !ok || len(section["blocks"].([]any)) != 1 {
		t.Fatalf("settings list blocks %v", section["blocks"])
	}
	as.Delete("/support/blocks/" + strconv.FormatInt(block.ID, 10)).AssertRedirect("/settings")
	visitor.Post("/support", start).AssertRedirect("/support")
}

func TestSupportDeletesFilesOfLongEndedChats(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, url.Values{"file_days": {"30"}})

	ann, old := visit(t, client, "Ann", "Look")
	ann.Upload("/support/messages", nil, webtest.File{Field: "file", Name: "old.png", Content: pngBytes}).AssertRedirect("/support")
	as.Delete(desk(old)).AssertRedirect("/support/chats")
	if _, err := db.Table("support_conversations").WhereEq("id", old.ID).
		Update(client.Context(), db.Values{"closed_at": time.Now().AddDate(0, 0, -31)}); err != nil {
		t.Fatal(err)
	}
	bob, _ := visit(t, client, "Bob", "Look")
	bob.Upload("/support/messages", nil, webtest.File{Field: "file", Name: "new.png", Content: pngBytes}).AssertRedirect("/support")

	files := func(name string) support.Message {
		m, err := model.Query[support.Message]().WhereEq("attachment_name", name).First(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	oldPath := *files("old.png").AttachmentPath
	for _, task := range support.Module.Schedule {
		if task.Name == "purge-support-files" {
			if err := task.Run(client.Context()); err != nil {
				t.Fatal(err)
			}
		}
	}

	if m := files("old.png"); m.AttachmentPath != nil || m.AttachmentType != nil {
		t.Fatalf("old file kept: %+v", m)
	}
	if gone, err := tenancy.PrivateDisk(client.Context()).Missing(client.Context(), oldPath); err != nil || !gone {
		t.Fatalf("old file still on disk (missing=%v err=%v)", gone, err)
	}
	if files("new.png").AttachmentPath == nil {
		t.Fatal("an open chat's file should stay")
	}
}
