package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/internal/tenancy"
	"app/mails"
	"app/models"
	"app/modules/support"
)

func TestSupportRemindsWhoeverIsAway(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	emails := mailtest.New(client)
	as := client.ActingAs(&admin)
	as.Put("/support/settings", url.Values{"mode": {"own"}, "strategy": {"random"}, "agents[0]": {strconv.FormatInt(admin.ID, 10)}}).
		AssertRedirect("/support/settings")
	as.Get("/support/chats").AssertOK()

	visitor := client.NewBrowser()
	visitor.Post("/support", url.Values{
		"name": {"Ann"}, "email": {"ann@example.com"}, "language": {"en"}, "body": {"Hello"},
	}).AssertRedirect("/support")
	chat := onlyChat(t, client, "Ann")
	desk := "/support/chats/" + strconv.FormatInt(chat.ID, 10)
	cache := tenancy.Cache(client.Context())

	// The agent closed their desk: the next messages remind them once.
	if err := cache.Forget(client.Context(), "support:online:"+strconv.FormatInt(admin.ID, 10)); err != nil {
		t.Fatal(err)
	}
	visitor.Post("/support/messages", url.Values{"body": {"Anyone?"}}).AssertRedirect("/support")
	visitor.Post("/support/messages", url.Values{"body": {"Hello??"}}).AssertRedirect("/support")
	reminded, err := model.Query[models.Notification]().Where("type", "=", support.NotifyMessage).Count(client.Context())
	if err != nil || reminded != 1 {
		t.Fatalf("agent reminders=%d err=%v", reminded, err)
	}

	// The visitor left: the agent's reply reaches them by email.
	if err := cache.Forget(client.Context(), "support:visitor-online:"+strconv.FormatInt(chat.ID, 10)); err != nil {
		t.Fatal(err)
	}
	as.Post(desk+"/messages", url.Values{"body": {"Sorry, I'm back"}}).AssertRedirect(desk)
	var toVisitor []string
	for _, sent := range emails.Queued[mails.Letter]() {
		if sent.Mailable.Action.String() == "Open the chat" {
			toVisitor = append(toVisitor, sent.Mailable.Lines[0].String())
		}
	}
	if len(toVisitor) != 1 || toVisitor[0] != "Sorry, I'm back" {
		t.Fatalf("emails to the visitor=%q", toVisitor)
	}
}

func TestSupportAgentsShareQuickReplies(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin).WithHeader("Referer", "http://example.com/support/chats")

	as.Post("/support/replies", url.Values{"title": {""}, "body": {"x"}}).AssertInvalid("title")
	as.Post("/support/replies", url.Values{"title": {"Hi"}, "body": {"Hello, how can I help?"}}).AssertRedirect("/support/chats")
	reply, err := model.Query[support.QuickReply]().First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := "/support/replies/" + strconv.FormatInt(reply.ID, 10)
	as.Put(path, url.Values{"title": {"Hello"}, "body": {"Hello!"}}).AssertRedirect("/support/chats")
	as.Get("/support/chats").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("quick_replies", 1).Equals("quick_replies.0.title", "Hello").Etc()
	})
	as.Delete(path).AssertRedirect("/support/chats")
	client.AssertDatabaseMissing("support_quick_replies", db.Values{"id": reply.ID})
}

func TestSupportChatsCarryImagesOnlyTheirSidesCanOpen(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Put("/support/settings", url.Values{"mode": {"own"}, "strategy": {"random"}}).AssertRedirect("/support/settings")

	visitor := client.NewBrowser()
	visitor.Post("/support", url.Values{"name": {"Ann"}, "language": {"en"}, "body": {"Look"}}).AssertRedirect("/support")
	visitor.Upload("/support/messages", nil, webtest.File{Field: "file", Name: "page.png", Content: []byte("<html></html>")}).
		AssertInvalid("file")
	visitor.Upload("/support/messages", nil, webtest.File{Field: "file", Name: "shot.png", Content: pngBytes}).
		AssertRedirect("/support")

	chat := onlyChat(t, client, "Ann")
	m, err := model.Query[support.Message]().WhereNotNull("attachment_path").First(client.Context())
	if err != nil || m.Body != "" || m.AttachmentName == nil || *m.AttachmentName != "shot.png" {
		t.Fatalf("message=%+v err=%v", m, err)
	}
	id := strconv.FormatInt(m.ID, 10)
	visitor.Get("/support/files/"+id).AssertOK().AssertHeader("Content-Type", "image/png")
	client.NewBrowser().Get("/support/files/" + id).AssertNotFound()
	as.Get("/support/chats/" + strconv.FormatInt(chat.ID, 10) + "/files/" + id).AssertOK()
}

func TestSupportWidgetScriptOpensTheChat(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.Get("/support/widget.js").AssertOK().AssertSee("support is off")
	client.ActingAs(&admin).Put("/support/settings", url.Values{"mode": {"own"}, "strategy": {"random"}}).
		AssertRedirect("/support/settings")
	client.Get("/support/widget.js").AssertOK().
		AssertHeaderContains("Content-Type", "javascript").
		AssertSee(`/support"`).
		AssertSee("support-chat-button")
}
