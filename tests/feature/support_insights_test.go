package feature_test

import (
	"net/url"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
	"app/modules/support"
)

// ownSupport turns on the workspace's own chat with agents, plus any other
// settings in extra.
func ownSupport(t *testing.T, as *laraveltest.Client, agents []models.User, extra url.Values) {
	t.Helper()
	values := url.Values{"mode": {"own"}, "strategy": {"sequence"}, "recall_minutes": {"2"}, "edit_minutes": {"5"}}
	for i, a := range agents {
		values.Set("agents["+strconv.Itoa(i)+"]", strconv.FormatInt(a.ID, 10))
	}
	for k, v := range extra {
		values[k] = v
	}
	as.Put("/admin/support/settings", values).AssertRedirect("/admin/support/settings")
}

func visit(t *testing.T, client *laraveltest.Client, name, body string) (*laraveltest.Client, support.Conversation) {
	t.Helper()
	visitor := client.NewBrowser()
	visitor.Post("/support", url.Values{"name": {name}, "language": {"en"}, "body": {body}, "page": {"https://shop.example.com/pricing"}}).
		AssertRedirect("/support")
	return visitor, onlyChat(t, client, name)
}

func desk(c support.Conversation) string {
	return "/admin/support/chats/" + strconv.FormatInt(c.ID, 10)
}

func TestSupportChatsAreRatedOnceAfterTheyEnd(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, nil)
	as.Get("/admin/support/chats").AssertOK()

	visitor, chat := visit(t, client, "Ann", "Hello")
	visitor.Post("/support/rating", url.Values{"rating": {"5"}}).AssertInvalid("rating")

	as.Post(desk(chat)+"/messages", url.Values{"body": {"Hi Ann"}}).AssertRedirect(desk(chat))
	as.Delete(desk(chat)).AssertRedirect("/admin/support/chats")
	chat = onlyChat(t, client, "Ann")
	if chat.FirstResponseAt == nil || chat.ClosedAt == nil {
		t.Fatalf("first response=%v closed=%v", chat.FirstResponseAt, chat.ClosedAt)
	}

	visitor.Post("/support/rating", url.Values{"rating": {"6"}}).AssertInvalid("rating")
	visitor.Post("/support/rating", url.Values{"rating": {"4"}, "comment": {"Quick"}}).AssertRedirect("/support")
	client.AssertDatabaseHas("support_conversations", db.Values{"id": chat.ID, "rating": 4, "rating_comment": "Quick"})
	visitor.Post("/support/rating", url.Values{"rating": {"1"}}).AssertInvalid("rating")
	client.AssertDatabaseHas("support_conversations", db.Values{"id": chat.ID, "rating": 4})
}

func TestSupportNotesStayAmongAgents(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	agent := userWith(t, client, "agent@example.com")
	ownSupport(t, as, []models.User{agent}, nil)
	helper := client.ActingAs(&agent)
	helper.Get("/admin/support/chats").AssertOK()

	visitor, chat := visit(t, client, "Ann", "Hello")
	helper.Post(desk(chat)+"/messages", url.Values{"body": {"Hi"}}).AssertRedirect(desk(chat))
	// Anyone at the desk may note, without taking the chat.
	as.Post(desk(chat)+"/messages", url.Values{"body": {"VIP, be nice"}, "note": {"1"}}).AssertRedirect(desk(chat))
	client.AssertDatabaseHas("support_conversations", db.Values{"id": chat.ID, "agent_id": agent.ID})

	// The visitor sees their message, who joined and the reply; agents the note too.
	visitor.Get("/support").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("conversation.messages", 3).
			Equals("conversation.messages.1.sender", support.FromSystem).
			Equals("conversation.messages.1.body", "agent@example.com joined the chat.").Etc()
	})
	helper.Get(desk(chat)).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("conversation.messages", 4).Etc()
	})
}

func TestSupportDeskSearchesPastChats(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, nil)
	as.Get("/admin/support/chats").AssertOK()

	_, ann := visit(t, client, "Ann", "Where is my parcel?")
	visit(t, client, "Bob", "Hello")
	as.Delete(desk(ann)).AssertRedirect("/admin/support/chats")

	for query, want := range map[string]string{
		"":                      "Bob",
		"?tab=history":          "Ann",
		"?tab=history&q=PARCEL": "Ann",
		"?tab=open&q=bob":       "Bob",
		"?tab=open&agent=" + strconv.FormatInt(admin.ID, 10): "Bob",
	} {
		as.Get("/admin/support/chats" + query).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("conversations", 1).Equals("conversations.0.visitor_name", want).Etc()
		})
	}
}

func TestSupportStatsSumChatsByAgent(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	agent := userWith(t, client, "agent@example.com")
	ownSupport(t, as, []models.User{agent}, nil)
	helper := client.ActingAs(&agent)
	helper.Get("/admin/support/chats").AssertOK()

	visitor, chat := visit(t, client, "Ann", "Hello")
	visit(t, client, "Bob", "Hi")
	helper.Post(desk(chat)+"/messages", url.Values{"body": {"Hi Ann"}}).AssertRedirect(desk(chat))
	helper.Delete(desk(chat)).AssertRedirect("/admin/support/chats")
	visitor.Post("/support/rating", url.Values{"rating": {"5"}}).AssertRedirect("/support")

	as.Get("/admin/support/stats").AssertOK().AssertInertia("admin/support/Stats").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("total.chats", 2).Equals("total.closed", 1).Equals("total.rated", 1).Equals("total.rating", 5).
			Count("agents", 1).Equals("agents.0.name", agent.Name).Equals("agents.0.chats", 2).Etc()
	})
	// Agents answer chats; the stats are for whoever runs the desk.
	helper.Get("/admin/support/stats").AssertForbidden()
}

func TestSupportOnlyGivesChatsToAvailableAgentsWithRoom(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	agent := userWith(t, client, "agent@example.com")
	ownSupport(t, as, []models.User{agent}, url.Values{"capacity": {"1"}})
	helper := client.ActingAs(&agent)
	helper.Get("/admin/support/chats").AssertOK()

	helper.Put("/admin/support/status", url.Values{"status": {"lunch"}}).AssertInvalid("status")
	helper.Put("/admin/support/status", url.Values{"status": {support.StatusBusy}}).AssertRedirect("/admin/support/chats")
	if _, ann := visit(t, client, "Ann", "Hello"); ann.AgentID != nil {
		t.Fatalf("a busy agent got a chat")
	}

	// Taking chats again, the agent's desk takes Ann from the queue.
	helper.Put("/admin/support/status", url.Values{"status": {support.StatusAvailable}}).AssertRedirect("/admin/support/chats")
	client.AssertDatabaseHas("support_conversations", db.Values{"visitor_name": "Ann", "agent_id": agent.ID})
	client.AssertDatabaseHas("notifications", db.Values{"user_id": agent.ID, "type": support.NotifyAssigned})
	if _, bob := visit(t, client, "Bob", "Hello"); bob.AgentID != nil {
		t.Fatalf("an agent at capacity got a chat")
	}
	helper.Delete(desk(onlyChat(t, client, "Ann"))).AssertRedirect("/admin/support/chats")
	client.AssertDatabaseHas("support_conversations", db.Values{"visitor_name": "Bob", "agent_id": agent.ID})
}

func TestSupportWaitsOutsideBusinessHours(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	tomorrow := int(time.Now().UTC().AddDate(0, 0, 1).Weekday())
	if tomorrow == 0 {
		tomorrow = 7
	}
	ownSupport(t, as, []models.User{admin}, url.Values{
		"hours[enabled]": {"1"}, "hours[days][0]": {strconv.Itoa(tomorrow)},
		"hours[start]": {"00:00"}, "hours[end]": {"23:59"},
	})
	as.Get("/admin/support/chats").AssertOK()

	client.NewBrowser().Get("/support").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("open", false).Etc()
	})
	if _, ann := visit(t, client, "Ann", "Hello"); ann.AgentID != nil {
		t.Fatalf("a chat was assigned outside business hours")
	}
	as.Put("/admin/support/settings", url.Values{"mode": {"own"}, "strategy": {"random"}, "hours[enabled]": {"1"}, "hours[start]": {"9:00"}}).
		AssertInvalid("hours.days", "hours.start", "hours.end")
}

func TestSupportBusinessHoursSpanMidnight(t *testing.T) {
	t.Parallel()
	night := support.Hours{Enabled: true, Days: []int{5}, Start: "22:00", End: "02:00"}
	friday := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC) // a Friday
	for at, want := range map[string]bool{
		"21:59": false, "22:00": true, "23:30": true,
		"+01:59": true, "+02:00": false, // Saturday morning, still Friday's shift
	} {
		day := friday
		if at[0] == '+' {
			day, at = day.AddDate(0, 0, 1), at[1:]
		}
		clock, _ := time.Parse("15:04", at)
		now := day.Add(time.Duration(clock.Hour())*time.Hour + time.Duration(clock.Minute())*time.Minute)
		if got := night.Open(now, time.UTC); got != want {
			t.Errorf("%s: open=%v, want %v", now.Format(time.DateTime), got, want)
		}
	}
	if !(support.Hours{}).Open(friday, time.UTC) {
		t.Error("without business hours support is always open")
	}
}

func TestSupportEndsIdleChats(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, url.Values{"idle_minutes": {"30"}})

	_, ann := visit(t, client, "Ann", "Hello")
	_, bob := visit(t, client, "Bob", "Hello")
	if _, err := db.Table("support_conversations").WhereEq("id", ann.ID).
		Update(client.Context(), db.Values{"last_message_at": time.Now().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	for _, task := range support.Module.Schedule {
		if task.Name == "close-idle-support-chats" {
			if err := task.Run(client.Context()); err != nil {
				t.Fatal(err)
			}
		}
	}
	client.AssertDatabaseHas("support_conversations", db.Values{"id": ann.ID, "status": support.StatusClosed})
	client.AssertDatabaseHas("support_conversations", db.Values{"id": bob.ID, "status": support.StatusOpen})
}

func TestSupportDeskShowsWhoIsAsking(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, nil)

	visitor := client.NewBrowser().WithHeader("User-Agent",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36")
	visitor.Post("/support", url.Values{"name": {"Ann"}, "language": {"en"}, "body": {"Hi"}, "page": {"https://shop.example.com/cart"}}).
		AssertRedirect("/support")
	chat := onlyChat(t, client, "Ann")

	as.Get(desk(chat)).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("conversation.visitor_page", "https://shop.example.com/cart").
			Equals("about.device.browser", "Chrome").Equals("about.device.os", "Windows").Etc()
	})
	if n, err := model.Query[support.Conversation]().WhereNotNull("visitor_ip").Count(client.Context()); err != nil || n != 1 {
		t.Fatalf("visitor ip kept on %d chats, err=%v", n, err)
	}
}

func TestSupportQueueGoesToTheNextAgentFree(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	first, second := userWith(t, client, "first@example.com"), userWith(t, client, "second@example.com")
	ownSupport(t, as, []models.User{first, second}, nil)

	// Nobody's desk is open: the chat queues, then goes to whoever opens theirs.
	_, ann := visit(t, client, "Ann", "Hello")
	if ann.AgentID != nil {
		t.Fatalf("queued chat went to %d", *ann.AgentID)
	}
	client.ActingAs(&first).Get("/admin/support/chats").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("filter.tab", "mine").Equals("counts.mine", 1).Equals("counts.queue", 0).Etc()
	})
	client.AssertDatabaseHas("support_conversations", db.Values{"id": ann.ID, "agent_id": first.ID})

	// With both online, the new chat goes to the one holding fewer.
	client.ActingAs(&second).Get("/admin/support/chats").AssertOK()
	if _, bob := visit(t, client, "Bob", "Hello"); bob.AgentID == nil || *bob.AgentID != second.ID {
		t.Fatalf("bob's chat went to %v, not the agent with none", bob.AgentID)
	}
}

func TestSupportDeskShowsWhatAwaitsAReply(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	agent := userWith(t, client, "agent@example.com")
	ownSupport(t, as, []models.User{admin, agent}, nil)
	as.Get("/admin/support/chats").AssertOK()

	visitor, chat := visit(t, client, "Ann", "Hello")
	if onlyChat(t, client, "Ann").AwaitingSince == nil {
		t.Fatal("a new chat should await a reply")
	}
	as.Get("/admin/support/chats").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("counts.awaiting", 1).Etc()
	})
	as.Post(desk(chat)+"/messages", url.Values{"body": {"Hi"}}).AssertRedirect(desk(chat))
	if onlyChat(t, client, "Ann").AwaitingSince != nil {
		t.Fatal("a reply should clear awaiting")
	}
	visitor.Post("/support/messages", url.Values{"body": {"Still there?"}}).AssertRedirect("/support")
	if onlyChat(t, client, "Ann").AwaitingSince == nil {
		t.Fatal("the visitor's next message should await a reply again")
	}

	// Handing over leaves the note for agents alone.
	as.Put(desk(chat)+"/agent", url.Values{"agent_id": {strconv.FormatInt(agent.ID, 10)}, "note": {"Wants a refund"}}).
		AssertRedirect(desk(chat))
	client.AssertDatabaseHas("support_messages", db.Values{"conversation_id": chat.ID, "sender": support.FromNote, "body": "Wants a refund"})
	client.AssertDatabaseHas("support_conversations", db.Values{"id": chat.ID, "agent_id": agent.ID})
}

func TestSupportHandsUnansweredChatsToAnotherAgent(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	slow, quick := userWith(t, client, "slow@example.com"), userWith(t, client, "quick@example.com")
	ownSupport(t, as, []models.User{slow, quick}, url.Values{"reassign_minutes": {"5"}})
	client.ActingAs(&slow).Get("/admin/support/chats").AssertOK()
	_, ann := visit(t, client, "Ann", "Hello?")
	client.AssertDatabaseHas("support_conversations", db.Values{"id": ann.ID, "agent_id": slow.ID})

	// Within the limit the chat stays; past it, it goes to the other agent.
	other := client.ActingAs(&quick)
	other.Get("/admin/support/chats").AssertOK()
	client.AssertDatabaseHas("support_conversations", db.Values{"id": ann.ID, "agent_id": slow.ID})
	long := time.Now().Add(-10 * time.Minute)
	if _, err := db.Table("support_conversations").WhereEq("id", ann.ID).
		Update(client.Context(), db.Values{"awaiting_since": long, "assigned_at": long}); err != nil {
		t.Fatal(err)
	}
	other.Get("/admin/support/chats").AssertOK()
	client.AssertDatabaseHas("support_conversations", db.Values{"id": ann.ID, "agent_id": quick.ID})
	client.AssertDatabaseHas("notifications", db.Values{"user_id": quick.ID, "type": support.NotifyAssigned})

	// The new agent's clock starts afresh: the chat doesn't bounce back.
	client.ActingAs(&slow).Get("/admin/support/chats").AssertOK()
	client.AssertDatabaseHas("support_conversations", db.Values{"id": ann.ID, "agent_id": quick.ID})
}

func TestSupportAgentsFileChatsUnderCategories(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, url.Values{"tags[0]": {"Sales"}, "tags[1]": {"Refund"}})
	as.Get("/admin/support/chats").AssertOK()

	_, ann := visit(t, client, "Ann", "My money back")
	visit(t, client, "Bob", "Hello")
	as.Put(desk(ann)+"/tag", url.Values{"tag": {"Other"}}).AssertInvalid("tag")
	as.Put(desk(ann)+"/tag", url.Values{"tag": {"Refund"}}).AssertRedirect(desk(ann))
	as.Delete(desk(ann)).AssertRedirect("/admin/support/chats")

	as.Get("/admin/support/chats?tab=history&tag=Refund").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("conversations", 1).Equals("conversations.0.tag", "Refund").Equals("tags.1", "Refund").Etc()
	})
	as.Get("/admin/support/chats?tab=open&tag=Refund").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("conversations", 0).Etc()
	})
	as.Get("/admin/support/stats").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("tags", 2).Equals("tags.0.tag", "").Equals("tags.0.chats", 1).
			Equals("tags.1.tag", "Refund").Equals("tags.1.chats", 1).Etc()
	})
	// Ended chats can still be filed, and unfiled.
	as.Put(desk(ann)+"/tag", url.Values{"tag": {""}}).AssertRedirect(desk(ann))
	client.AssertDatabaseHas("support_conversations", db.Values{"id": ann.ID, "tag": nil})
}

func TestSupportDeskAlertsOnEachVisitorMessage(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	agent := userWith(t, client, "agent@example.com")
	ownSupport(t, as, []models.User{agent}, nil)
	helper := client.ActingAs(&agent)
	helper.Get("/admin/support/chats").AssertOK()

	latest := func(c *laraveltest.Client) int64 {
		var id int64
		c.Get("/admin/support/chats").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("latest_ask", func(v float64) bool { id = int64(v); return true }).Etc()
		})
		return id
	}
	visitor, _ := visit(t, client, "Ann", "Hello")
	first := latest(helper)
	visitor.Post("/support/messages", url.Values{"body": {"Still there?"}}).AssertRedirect("/support")
	if again := latest(helper); first == 0 || again <= first {
		t.Fatalf("the agent's alert id went %d → %d, want it to grow", first, again)
	}
	// Someone else's chat, once taken, doesn't alert an overseer.
	if id := latest(as); id != 0 {
		t.Fatalf("overseer alerted for another agent's chat: %d", id)
	}
}
