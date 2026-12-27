package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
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
	as.Put("/admin/support/settings", url.Values{"mode": {"own"}, "strategy": {"random"}, "agents[0]": {strconv.FormatInt(admin.ID, 10)}}).
		AssertRedirect("/admin/support/settings")
	as.Get("/admin/support/chats").AssertOK()

	visitor := client.NewBrowser()
	visitor.Post("/support", url.Values{
		"name": {"Ann"}, "email": {"ann@example.com"}, "language": {"en"}, "body": {"Hello"},
	}).AssertRedirect("/support")
	chat := onlyChat(t, client, "Ann")
	desk := "/admin/support/chats/" + strconv.FormatInt(chat.ID, 10)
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

func TestSupportTellsAwayAgentsAChatIsQueued(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	mailtest.New(client)
	as := client.ActingAs(&admin)
	agent := userWith(t, client, "agent@example.com")
	queued := func(user models.User) int {
		t.Helper()
		n, err := model.Query[models.Notification]().WhereEq("type", support.NotifyQueued).WhereEq("user_id", user.ID).Count(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	// With no agent named, whoever oversees the desk hears of it.
	ownSupport(t, as, nil, nil)
	visit(t, client, "Ann", "Hello?")
	if queued(admin) != 1 || queued(agent) != 0 {
		t.Fatalf("admin=%d agent=%d", queued(admin), queued(agent))
	}

	// Else the agents do, once however much the visitor writes.
	ownSupport(t, as, []models.User{agent}, nil)
	bob, _ := visit(t, client, "Bob", "Hello?")
	bob.Post("/support/messages", url.Values{"body": {"Anyone?"}}).AssertRedirect("/support")
	if queued(admin) != 1 || queued(agent) != 1 {
		t.Fatalf("admin=%d agent=%d", queued(admin), queued(agent))
	}

	// A busy agent at their desk sees the queue there.
	helper := client.ActingAs(&agent)
	helper.Put("/admin/support/status", url.Values{"status": {support.StatusBusy}})
	helper.Get("/admin/support/chats").AssertOK()
	visit(t, client, "Cid", "Hello?")
	if queued(agent) != 1 {
		t.Fatalf("agent at the desk notified %d times", queued(agent))
	}
}

func TestSupportDeskTellsMembersFromVisitorsUsingTheirEmail(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, nil)
	as.Post("/admin/members", url.Values{
		"name": {"Alice"}, "phone": {""}, "email": {"alice@members.test"},
		"note": {""}, "status": {"active"}, "password": {"Password123"},
	}).AssertRedirect("/admin/members")
	ask := func(browser *laraveltest.Client, name string) support.Conversation {
		browser.Post("/support", url.Values{
			"name": {name}, "email": {"Alice@members.test"}, "language": {"en"}, "body": {"Hi"},
		}).AssertRedirect("/support")
		return onlyChat(t, client, name)
	}

	guest := ask(client.NewBrowser(), "Not Alice")
	as.Get(desk(guest)).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("conversation.requester_id", nil).Equals("about.member", nil).
			Equals("about.email_of_member", true).Etc()
	})

	signedIn := client.NewBrowser()
	signedIn.Post("/members/login", url.Values{"email": {"alice@members.test"}, "password": {"Password123"}}).
		AssertRedirect("/members/account")
	member := ask(signedIn, "Alice")
	as.Get(desk(member)).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("conversation.requester_id", *member.RequesterID).Equals("about.member.name", "Alice").
			Equals("about.email_of_member", false).Etc()
	})
}

func TestSupportAgentsShareQuickReplies(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin).WithHeader("Referer", "http://example.com/admin/support/chats")

	as.Post("/admin/support/replies", url.Values{"title": {""}, "body": {"x"}}).AssertInvalid("title")
	as.Post("/admin/support/replies", url.Values{"title": {"Hi"}, "body": {"Hello, how can I help?"}}).AssertRedirect("/admin/support/chats")
	reply, err := model.Query[support.QuickReply]().First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := "/admin/support/replies/" + strconv.FormatInt(reply.ID, 10)
	as.Put(path, url.Values{"title": {"Hello"}, "body": {"Hello!"}}).AssertRedirect("/admin/support/chats")
	as.Get("/admin/support/chats").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("quick_replies", 1).Equals("quick_replies.0.title", "Hello").Etc()
	})
	as.Delete(path).AssertRedirect("/admin/support/chats")
	client.AssertDatabaseMissing("support_quick_replies", db.Values{"id": reply.ID})
}

func TestSupportChatsCarryImagesOnlyTheirSidesCanOpen(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Put("/admin/support/settings", url.Values{"mode": {"own"}, "strategy": {"random"}}).AssertRedirect("/admin/support/settings")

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
	visitor.Get("/support/files/"+id).AssertOK().AssertHeader("Content-Type", "image/png").
		AssertHeader("Content-Disposition", "inline; filename=shot.png")
	client.NewBrowser().Get("/support/files/" + id).AssertNotFound()
	as.Get("/admin/support/chats/" + strconv.FormatInt(chat.ID, 10) + "/files/" + id).AssertOK()
}

func TestSupportWidgetScriptOpensTheChat(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.Get("/support/widget.js").AssertOK().AssertSee("support is off")
	client.ActingAs(&admin).Put("/admin/support/settings", url.Values{"mode": {"own"}, "strategy": {"random"}}).
		AssertRedirect("/admin/support/settings")
	client.Get("/support/widget.js").AssertOK().
		AssertHeaderContains("Content-Type", "javascript").
		AssertSee(`/support"`).
		AssertSee("support-chat-button")
}
