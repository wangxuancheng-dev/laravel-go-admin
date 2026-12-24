package feature_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/broadcasttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
	"app/modules/support"
)

func TestSupportGreetsTheVisitorAndEachAgent(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	agent := userWith(t, client, "agent@example.com")
	ownSupport(t, as, []models.User{agent}, url.Values{
		"welcome": {"Thanks for writing!"}, "greeting": {"Hi, I'm :name."},
	})
	client.ActingAs(&agent).Get("/support/chats").AssertOK()

	visitor, _ := visit(t, client, "Ann", "Hello")
	visitor.Get("/support").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("conversation.messages", 4).
			Equals("conversation.messages.1.sender", support.FromBot).
			Equals("conversation.messages.1.body", "Thanks for writing!").
			Equals("conversation.messages.2.sender", support.FromSystem).
			Equals("conversation.messages.3.body", "Hi, I'm agent@example.com.").Etc()
	})
	// Canned lines are no reply: the visitor still awaits one.
	chat := onlyChat(t, client, "Ann")
	if chat.AwaitingSince == nil || chat.FirstResponseAt != nil {
		t.Fatalf("awaiting=%v first response=%v", chat.AwaitingSince, chat.FirstResponseAt)
	}
}

func TestSupportTellsQueuedVisitorsTheirPlace(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	agent := userWith(t, client, "agent@example.com")
	ownSupport(t, client.ActingAs(&admin), []models.User{agent}, url.Values{"capacity": {"1"}})

	ann, _ := visit(t, client, "Ann", "Hello")
	ann.Get("/support").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Has("conversation.queue_position")
		props.Equals("conversation.agent_id", nil).Etc()
	})
	bob, _ := visit(t, client, "Bob", "Hello")
	place := func(visitor *laraveltest.Client, want int) {
		visitor.Get("/support").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("conversation.queue_position", want).Etc()
		})
	}
	place(ann, 1)
	place(bob, 2)

	// The agent, free for one chat, comes in and takes Ann; Bob moves up.
	client.ActingAs(&agent).Get("/support/chats").AssertOK()
	place(ann, 0)
	place(bob, 1)
}

func TestSupportShowsWhatEachSideHasRead(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, nil)
	as.Get("/support/chats").AssertOK()
	visitor, chat := visit(t, client, "Ann", "Hello")

	as.Get(desk(chat)).AssertOK()
	if onlyChat(t, client, "Ann").AgentReadAt == nil {
		t.Fatal("opening the chat should mark the visitor's message read")
	}
	as.Post(desk(chat)+"/messages", url.Values{"body": {"Hi"}}).AssertRedirect(desk(chat))
	if onlyChat(t, client, "Ann").VisitorReadAt != nil {
		t.Fatal("the visitor hasn't seen the reply yet")
	}
	visitor.Get("/support").AssertOK()
	as.Get(desk(chat)).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where[string]("conversation.visitor_read_at", func(at string) bool { return at != "" }).Etc()
	})
}

func TestSupportTellsTheOtherSideSomeoneIsTyping(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	broadcasts := broadcasttest.New(client)
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, nil)
	as.Get("/support/chats").AssertOK()
	visitor, chat := visit(t, client, "Ann", "Hello")

	visitor.Post("/support/typing", nil).AssertNoContent()
	as.Post(desk(chat)+"/typing", nil).AssertNoContent()
	broadcasts.AssertBroadcasted(func(e support.ChatTyping, b broadcasttest.Broadcast) bool {
		return e.From == support.FromVisitor && e.ConversationID == chat.ID
	})
	broadcasts.AssertBroadcasted(func(e support.ChatTyping, b broadcasttest.Broadcast) bool {
		return e.From == support.FromAgent && e.ConversationID == chat.ID
	})
}

func TestSupportChatsCarryDocumentsAsDownloads(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, nil)
	visitor, chat := visit(t, client, "Ann", "My invoice")

	pdf := []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")
	visitor.Upload("/support/messages", nil, webtest.File{Field: "file", Name: "invoice.pdf", Content: pdf}).
		AssertRedirect("/support")
	visitor.Upload("/support/messages", nil, webtest.File{Field: "file", Name: "tool.exe", Content: []byte("MZ\x90\x00")}).
		AssertInvalid("file")

	m, err := model.Query[support.Message]().WhereNotNull("attachment_path").First(client.Context())
	if err != nil || m.AttachmentType == nil || *m.AttachmentType != "application/pdf" {
		t.Fatalf("message=%+v err=%v", m, err)
	}
	res := as.Get(desk(chat) + "/files/" + strconv.FormatInt(m.ID, 10)).AssertOK()
	if disposition := res.Header.Get("Content-Disposition"); !strings.HasPrefix(disposition, "attachment") {
		t.Fatalf("Content-Disposition=%q", disposition)
	}
}
