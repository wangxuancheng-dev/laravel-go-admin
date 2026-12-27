package feature_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/broadcast"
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
	client.ActingAs(&agent).Get("/admin/support/chats").AssertOK()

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
	client.ActingAs(&agent).Get("/admin/support/chats").AssertOK()
	place(ann, 0)
	place(bob, 1)
}

func TestSupportShowsWhatEachSideHasRead(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, nil)
	as.Get("/admin/support/chats").AssertOK()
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
	as.Get("/admin/support/chats").AssertOK()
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

func TestSupportPushesChatChangesToTheVisitorAndTheDesk(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	broadcasts := broadcasttest.New(client)
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, nil)
	as.Get("/admin/support/chats").AssertOK()
	_, chat := visit(t, client, "Ann", "Hello")

	as.Post(desk(chat)+"/messages", url.Values{"body": {"Hi"}}).AssertRedirect(desk(chat))
	visitorChannel := "support.chats." + strconv.FormatInt(chat.ID, 10)
	broadcasts.AssertBroadcasted(func(e support.ChatUpdated, b broadcasttest.Broadcast) bool {
		var visitor, agents bool
		for _, c := range e.Channels {
			visitor = visitor || (c.Kind() == broadcast.PublicChannel && strings.HasSuffix(c.Name(), visitorChannel))
			agents = agents || (c.Kind() == broadcast.PrivateChannel && strings.HasSuffix(c.Name(), "support.desk"))
		}
		return e.ConversationID == chat.ID && visitor && agents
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

func TestSupportChatsPageBackThroughHistoryAndSearchIt(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, nil)
	visitor, chat := visit(t, client, "Ann", "Hello")
	for i := range 60 {
		body := "line " + strconv.Itoa(i)
		if i == 5 {
			body = "where is the needle"
		}
		if err := model.Create(client.Context(), &support.Message{ConversationID: chat.ID, Sender: support.FromVisitor, Body: body}); err != nil {
			t.Fatal(err)
		}
	}
	note := support.Message{ConversationID: chat.ID, Sender: support.FromNote, UserID: &admin.ID, Body: "needle found"}
	if err := model.Create(client.Context(), &note); err != nil {
		t.Fatal(err)
	}

	total, err := model.Query[support.Message]().WhereEq("conversation_id", chat.ID).WhereNe("sender", support.FromNote).Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	var first int64
	visitor.Get("/support").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("conversation.messages", 50).Equals("conversation.has_older", true).
			Where[float64]("conversation.messages.0.id", func(id float64) bool { first = int64(id); return true }).Etc()
	})
	visitor.GetJSON("/support/messages?before="+strconv.FormatInt(first, 10)).AssertOK().
		AssertJSONCount("messages", int(total)-50).AssertJSONPath("has_older", false)

	// The desk's list previews the last thing said, never a note.
	as.Get("/admin/support/chats?tab=open").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("previews."+strconv.FormatInt(chat.ID, 10), "line 59").Etc()
	})

	// Agents find notes too; the visitor never does.
	as.GetJSON(desk(chat)+"/messages?q=needle").AssertOK().AssertJSONCount("messages", 2)
	visitor.GetJSON("/support/messages?q=needle").AssertOK().AssertJSONCount("messages", 1).
		AssertJSONPath("messages.0.body", "where is the needle")
}

func TestSupportRepliesQuoteAMessageOfTheirChat(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, nil)
	as.Get("/admin/support/chats").AssertOK()
	visitor, chat := visit(t, client, "Ann", "Where is my order?")
	_, other := visit(t, client, "Bob", "Hello")
	id := func(c support.Conversation) string {
		m, err := model.Query[support.Message]().WhereEq("conversation_id", c.ID).WhereEq("sender", support.FromVisitor).First(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		return strconv.FormatInt(m.ID, 10)
	}
	question := id(chat)

	as.Post(desk(chat)+"/messages", url.Values{"body": {"On its way"}, "reply_to": {question}}).AssertRedirect(desk(chat))
	as.Post(desk(chat)+"/messages", url.Values{"body": {"Wrong chat"}, "reply_to": {id(other)}}).AssertInvalid("body")
	visitor.GetJSON("/support/messages?q=way").AssertOK().
		AssertJSONPath("messages.0.reply_to.body", "Where is my order?").
		AssertJSONPath("messages.0.reply_to.sender", support.FromVisitor)

	// A file quotes by its name.
	name, kind := "invoice.pdf", "application/pdf"
	file := support.Message{ConversationID: chat.ID, Sender: support.FromVisitor, AttachmentName: &name, AttachmentType: &kind}
	if err := model.Create(client.Context(), &file); err != nil {
		t.Fatal(err)
	}
	as.Post(desk(chat)+"/messages", url.Values{"body": {"Got the invoice"}, "reply_to": {strconv.FormatInt(file.ID, 10)}}).AssertRedirect(desk(chat))
	visitor.GetJSON("/support/messages?q=invoice").AssertOK().
		AssertJSONPath("messages.0.reply_to.attachment_name", "invoice.pdf").
		AssertJSONPath("messages.0.reply_to.attachment_type", "application/pdf")

	// A note may quote a note, but nothing the visitor sees may.
	as.Post(desk(chat)+"/messages", url.Values{"body": {"VIP customer"}, "note": {"1"}}).AssertRedirect(desk(chat))
	note, err := model.Query[support.Message]().WhereEq("sender", support.FromNote).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	noteID := strconv.FormatInt(note.ID, 10)
	as.Post(desk(chat)+"/messages", url.Values{"body": {"Agreed"}, "note": {"1"}, "reply_to": {noteID}}).AssertRedirect(desk(chat))
	as.Post(desk(chat)+"/messages", url.Values{"body": {"Leak"}, "reply_to": {noteID}}).AssertInvalid("body")
	visitor.Post("/support/messages", url.Values{"body": {"Leak"}, "reply_to": {noteID}}).AssertInvalid("body")
}

func TestSupportWritersRecallTheirOwnMessagesForTwoMinutes(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, nil)
	as.Get("/admin/support/chats").AssertOK()
	visitor, chat := visit(t, client, "Ann", "Hello")
	sent := func(sender string) string {
		m, err := model.Query[support.Message]().WhereEq("conversation_id", chat.ID).WhereEq("sender", sender).OrderByDesc("id").First(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		return strconv.FormatInt(m.ID, 10)
	}

	visitor.Post("/support/messages", url.Values{"body": {"my password is hunter2"}}).AssertRedirect("/support")
	mistake := sent(support.FromVisitor)
	as.Post(desk(chat)+"/messages", url.Values{"body": {"Hi Ann"}}).AssertRedirect(desk(chat))
	reply := sent(support.FromAgent)

	// Neither side takes back the other's words.
	visitor.Delete("/support/messages/" + reply).AssertNotFound()
	as.Delete(desk(chat) + "/messages/" + mistake).AssertNotFound()

	visitor.Delete("/support/messages/" + mistake).AssertRedirect("/support")
	as.GetJSON(desk(chat)+"/messages?q=hunter2").AssertOK().AssertJSONCount("messages", 0)
	visitor.Get("/support").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where[[]any]("conversation.messages", func(ms []any) bool {
			for _, m := range ms {
				if m := m.(map[string]any); m["recalled"] == true {
					return m["body"] == ""
				}
			}
			return false
		}).Etc()
	})

	client.Travel(3 * time.Minute)
	as.Delete(desk(chat)+"/messages/"+reply).AssertRedirect(desk(chat)).AssertFlash("error", "Messages can only be recalled within 2 minutes.")
	if _, err := model.Query[support.Message]().WhereEq("body", "Hi Ann").First(client.Context()); err != nil {
		t.Fatalf("a late recall should keep the reply: %v", err)
	}

	// Settings may turn recalling off.
	ownSupport(t, as, []models.User{admin}, url.Values{"recall_minutes": {"0"}})
	visitor.Post("/support/messages", url.Values{"body": {"Keep me"}}).AssertRedirect("/support")
	visitor.Delete("/support/messages/"+sent(support.FromVisitor)).AssertRedirect("/support").
		AssertFlash("error", "Messages can't be recalled.")
}

func TestSupportReadersReactToMessages(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, nil)
	as.Get("/admin/support/chats").AssertOK()
	visitor, chat := visit(t, client, "Ann", "Hello")
	as.Post(desk(chat)+"/messages", url.Values{"body": {"Shipped today"}}).AssertRedirect(desk(chat))
	as.Post(desk(chat)+"/messages", url.Values{"body": {"VIP customer"}, "note": {"1"}}).AssertRedirect(desk(chat))
	reply, err := model.Query[support.Message]().WhereEq("body", "Shipped today").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	note, err := model.Query[support.Message]().WhereEq("sender", support.FromNote).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(reply.ID, 10)

	visitor.Post("/support/messages/"+id+"/reactions", url.Values{"emoji": {"💩"}}).AssertInvalid("emoji")
	visitor.Post("/support/messages/"+id+"/reactions", url.Values{"emoji": {"👍"}}).AssertRedirect("/support")
	as.Post(desk(chat)+"/messages/"+id+"/reactions", url.Values{"emoji": {"👍"}}).AssertRedirect(desk(chat))
	visitor.GetJSON("/support/messages?q=Shipped").AssertOK().
		AssertJSONPath("messages.0.reactions.0.emoji", "👍").
		AssertJSONPath("messages.0.reactions.0.count", float64(2)).
		AssertJSONPath("messages.0.reactions.0.mine", true)

	// Picking another emoji replaces the reader's reaction; picking theirs again takes it back.
	visitor.Post("/support/messages/"+id+"/reactions", url.Values{"emoji": {"❤️"}}).AssertRedirect("/support")
	as.Post(desk(chat)+"/messages/"+id+"/reactions", url.Values{"emoji": {"👍"}}).AssertRedirect(desk(chat))
	as.GetJSON(desk(chat)+"/messages?q=Shipped").AssertOK().
		AssertJSONCount("messages.0.reactions", 1).
		AssertJSONPath("messages.0.reactions.0.emoji", "❤️").
		AssertJSONPath("messages.0.reactions.0.mine", false)

	// Visitors never reach the agents' notes.
	visitor.Post("/support/messages/"+strconv.FormatInt(note.ID, 10)+"/reactions", url.Values{"emoji": {"👍"}}).AssertNotFound()
}

func TestSupportAgentsEditTheirOwnMessages(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	other := userWith(t, client, "agent@example.com")
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin, other}, nil)
	as.Get("/admin/support/chats").AssertOK()
	visitor, chat := visit(t, client, "Ann", "Hello")
	as.Post(desk(chat)+"/messages", url.Values{"body": {"Your order shipped on Mondya"}}).AssertRedirect(desk(chat))
	m, err := model.Query[support.Message]().WhereEq("sender", support.FromAgent).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &support.Translation{MessageID: m.ID, Language: "en", Body: "stale"}); err != nil {
		t.Fatal(err)
	}
	edit := desk(chat) + "/messages/" + strconv.FormatInt(m.ID, 10)

	as.Put(edit, url.Values{"body": {""}}).AssertInvalid("body")
	client.ActingAs(&other).Put(edit, url.Values{"body": {"Hijacked"}}).AssertNotFound()
	as.Put(edit, url.Values{"body": {"Your order shipped on Monday"}}).AssertRedirect(desk(chat))

	visitor.GetJSON("/support/messages?q=Monday").AssertOK().
		AssertJSONPath("messages.0.body", "Your order shipped on Monday").
		AssertJSONPath("messages.0.edited", true).
		AssertJSONPath("messages.0.translation", "")

	// Agents still see what was first said; visitors don't.
	as.GetJSON(edit+"/edits").AssertOK().AssertJSONCount("edits", 1).
		AssertJSONPath("edits.0.body", "Your order shipped on Mondya")
	visitor.GetJSON("/support/messages/" + strconv.FormatInt(m.ID, 10) + "/edits").AssertNotFound()

	// A recall empties the chat's copy, but agents still see each version.
	as.Post(desk(chat)+"/messages", url.Values{"body": {"Card 4111"}}).AssertRedirect(desk(chat))
	slip, err := model.Query[support.Message]().WhereEq("body", "Card 4111").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	slipURL := desk(chat) + "/messages/" + strconv.FormatInt(slip.ID, 10)
	as.Put(slipURL, url.Values{"body": {"Card ****"}}).AssertRedirect(desk(chat))
	as.Delete(slipURL).AssertRedirect(desk(chat))
	as.GetJSON(desk(chat)+"/messages?q=Card").AssertOK().AssertJSONCount("messages", 0)
	as.GetJSON(slipURL+"/edits").AssertOK().AssertJSONCount("edits", 2).
		AssertJSONPath("edits.0.body", "Card 4111").AssertJSONPath("edits.1.body", "Card ****")

	// Visitors fix their own words, never the agent's.
	visitor.Post("/support/messages", url.Values{"body": {"Order 12345"}}).AssertRedirect("/support")
	mine, err := model.Query[support.Message]().WhereEq("body", "Order 12345").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	own := "/support/messages/" + strconv.FormatInt(mine.ID, 10)
	visitor.Put("/support/messages/"+strconv.FormatInt(m.ID, 10), url.Values{"body": {"Hijacked"}}).AssertNotFound()
	visitor.Put(own, url.Values{"body": {"Order 12346"}}).AssertRedirect("/support")
	as.GetJSON(desk(chat)+"/messages?q=12346").AssertOK().AssertJSONPath("messages.0.edited", true)

	// Editing has its own time, 5 minutes here.
	client.Travel(6 * time.Minute)
	as.Put(edit, url.Values{"body": {"Too late"}}).AssertRedirect(desk(chat)).
		AssertFlash("error", "Messages can only be edited within 5 minutes.")
	ownSupport(t, as, []models.User{admin, other}, url.Values{"edit_minutes": {"0"}})
	visitor.Put(own, url.Values{"body": {"Order 12347"}}).AssertRedirect("/support").
		AssertFlash("error", "Messages can't be edited.")
}

func TestSupportReadersDeleteMessagesForThemselvesOnly(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	other := userWith(t, client, "agent@example.com")
	as, colleague := client.ActingAs(&admin), client.ActingAs(&other)
	ownSupport(t, as, []models.User{admin, other}, nil)
	as.Get("/admin/support/chats").AssertOK()
	visitor, chat := visit(t, client, "Ann", "Hello")
	as.Post(desk(chat)+"/messages", url.Values{"body": {"Shipped today"}}).AssertRedirect(desk(chat))
	reply, err := model.Query[support.Message]().WhereEq("body", "Shipped today").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(reply.ID, 10)
	visitor.Post("/support/messages", url.Values{"body": {"Great"}, "reply_to": {id}}).AssertRedirect("/support")
	as.Post(desk(chat)+"/messages", url.Values{"body": {"Secret"}, "note": {"1"}}).AssertRedirect(desk(chat))
	note, err := model.Query[support.Message]().WhereEq("sender", support.FromNote).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	seen := func(reader *laraveltest.Client, path string, want int) {
		t.Helper()
		reader.GetJSON(path+"/messages?q=Shipped").AssertOK().AssertJSONCount("messages", want)
	}

	// The agent's copy goes, twice over at no harm; their colleague and the visitor keep theirs.
	as.Post(desk(chat)+"/messages/"+id+"/hides", nil).AssertRedirect(desk(chat))
	as.Post(desk(chat)+"/messages/"+id+"/hides", nil).AssertRedirect(desk(chat))
	seen(as, desk(chat), 0)
	seen(colleague, desk(chat), 1)
	seen(visitor, "/support", 1)
	as.Get("/admin/support/chats?tab=open&q=Shipped").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("conversations", 0).Etc()
	})

	// A reply that quotes it no longer repeats it to who deleted it.
	as.GetJSON(desk(chat) + "/messages?q=Great").AssertOK().AssertJSONMissingPath("messages.0.reply_to")
	colleague.GetJSON(desk(chat)+"/messages?q=Great").AssertOK().AssertJSONPath("messages.0.reply_to.body", "Shipped today")

	// The desk's preview skips what the agent deleted.
	great, err := model.Query[support.Message]().WhereEq("body", "Great").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	as.Post(desk(chat)+"/messages/"+strconv.FormatInt(great.ID, 10)+"/hides", nil).AssertRedirect(desk(chat))
	preview := "previews." + strconv.FormatInt(chat.ID, 10)
	as.Get("/admin/support/chats?tab=open").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals(preview, "Hello").Etc()
	})

	// Visitors can't reach notes or others' chats, and may still tidy an ended chat.
	visitor.Post("/support/messages/"+strconv.FormatInt(note.ID, 10)+"/hides", nil).AssertNotFound()
	stranger := client.NewBrowser()
	startChat(stranger, "Bob", "en", "Hi")
	stranger.Post("/support/messages/"+id+"/hides", nil).AssertNotFound()
	as.Delete(desk(chat)).AssertRedirect("/admin/support/chats")
	visitor.Post("/support/messages/"+id+"/hides", nil).AssertRedirect("/support")
	seen(visitor, "/support", 0)
	seen(colleague, desk(chat), 1)
}
