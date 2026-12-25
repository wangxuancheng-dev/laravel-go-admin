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
	as.Get("/admin/support/settings").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("blocks", 1).Etc()
	})
	as.Delete("/admin/support/blocks/" + strconv.FormatInt(block.ID, 10)).AssertRedirect("/admin/support/settings")
	visitor.Post("/support", start).AssertRedirect("/support")
}

func TestSupportDeletesFilesOfLongEndedChats(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, url.Values{"file_days": {"30"}})

	ann, old := visit(t, client, "Ann", "Look")
	ann.Upload("/support/messages", nil, webtest.File{Field: "file", Name: "old.png", Content: pngBytes}).AssertRedirect("/support")
	as.Delete(desk(old)).AssertRedirect("/admin/support/chats")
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

func TestSupportDeletesLongEndedChats(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, url.Values{"chat_days": {"30"}})

	ann, old := visit(t, client, "Ann", "Look")
	ann.Upload("/support/messages", nil, webtest.File{Field: "file", Name: "old.png", Content: pngBytes}).AssertRedirect("/support")
	as.Delete(desk(old)).AssertRedirect("/admin/support/chats")
	if _, err := db.Table("support_conversations").WhereEq("id", old.ID).
		Update(client.Context(), db.Values{"closed_at": time.Now().AddDate(0, 0, -31)}); err != nil {
		t.Fatal(err)
	}
	_, recent := visit(t, client, "Bob", "Hi")
	as.Delete(desk(recent)).AssertRedirect("/admin/support/chats")

	file, err := model.Query[support.Message]().WhereEq("attachment_name", "old.png").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range support.Module.Schedule {
		if task.Name == "purge-support-chats" {
			if err := task.Run(client.Context()); err != nil {
				t.Fatal(err)
			}
		}
	}

	client.AssertDatabaseMissing("support_conversations", db.Values{"id": old.ID})
	client.AssertDatabaseMissing("support_messages", db.Values{"conversation_id": old.ID})
	client.AssertDatabaseHas("support_conversations", db.Values{"id": recent.ID})
	if gone, err := tenancy.PrivateDisk(client.Context()).Missing(client.Context(), *file.AttachmentPath); err != nil || !gone {
		t.Fatalf("old file still on disk (missing=%v err=%v)", gone, err)
	}
}
